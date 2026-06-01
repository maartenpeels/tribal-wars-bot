# Design: ExtractUnits + Map Parser Fix

**Date:** 2026-06-01
**Refactor items:** #5 from `docs/refactor.md`

---

## Problem

Two parser bugs leave actions without reliable data:

1. `ExtractUnits` in `internal/client/parser/gamedata.go` is a stub that always returns an empty map. `FarmAction`, `ScavengeAction`, and `TroopsAction` all read `village.Units` — they have been operating with zero unit counts.

2. `ParseMapVillages` in `internal/client/parser/map.go` has a docstring claiming the format is tab-separated, while the code splits on commas. The actual wire format (verified against `testdata/map_village.txt`) is comma-separated — the docstring is wrong.

---

## Part 1 — ExtractUnits

### Data source

`screen=place&mode=units` (the rally-point troops tab). This page contains a `#units_home` table with a row labelled "Uit dit dorp" (From this village) that lists own troops currently at home, one `<td>` per unit type:

```html
<td style="text-align:center" data-unit-count="11" class='unit-item unit-item-spear'>11</td>
<td style="text-align:center" data-unit-count="10" class='unit-item unit-item-sword'>10</td>
<td style="text-align:center" data-unit-count="1"  class='unit-item unit-item-knight tooltip' title='...'>1</td>
```

Units with zero count are included in the row with `data-unit-count="0"` and an additional `hidden` class — they are present in the HTML and will be captured.

The "Totaal" row (summing own + foreign support) uses `<th>` elements and is not used.

### Scope

- **Track:** own troops physically at this village right now (`Units` field on `game.Village`).
- **Not tracked:** troops away on attacks or supporting other villages. No single page exposes this.

### Implementation

New file `internal/client/parser/place.go`. The existing stub in `gamedata.go` is removed.

Two compiled regexes:

```go
var reUitDitDorpRow = regexp.MustCompile(`(?s)>Uit dit dorp<.*?</tr>`)
var reUnitCount     = regexp.MustCompile(`data-unit-count="(\d+)" class='unit-item unit-item-([^'\s]+)`)
```

Algorithm:
1. Find the "Uit dit dorp" row with `reUitDitDorpRow`.
2. If not found, return empty map (not an error — valid for pages without this table).
3. Scan the row with `reUnitCount.FindAllStringSubmatch`, building `unit → count`.

Function signature is unchanged:

```go
func ExtractUnits(html string) (map[string]int, error)
```

No changes to `game.Village`, `TryUpdateVillage`, or `ParseVillage`. The `len(units) > 0` guard in `TryUpdateVillage` already prevents overwriting a populated map when visiting pages that don't include the units table.

### Tests

New file `internal/client/parser/place_test.go`, using `testdata/units.html` (captured from `screen=place&mode=units` with 11 spear, 10 sword, 1 knight at home):

- `TestExtractUnits_ReturnsHomeUnits`: assert `spear=11`, `sword=10`, `knight=1`, `axe=0`
- `TestExtractUnits_EmptyOnUnrelatedPage`: pass village overview HTML, assert empty map returned without error

---

## Part 2 — Map Parser Fix

### Problem

`ParseMapVillages` docstring says "tab-separated". The code uses `strings.Split(line, ",")`. The actual `/map/village.txt` format (verified against `testdata/map_village.txt`) is comma-separated:

```
1,chantika%27s+dorp,492,444,487856368,5063,0
2,Barbarendorp,520,488,0,329,0
```

The code is correct; the docstring is wrong.

### Implementation

In `internal/client/parser/map.go`:

1. Add a package-level constant:
   ```go
   // mapVillageDelimiter is the field separator used by /map/village.txt,
   // verified against a real server response (testdata/map_village.txt).
   const mapVillageDelimiter = ","
   ```
2. Replace the literal `","` in `strings.Split` with `mapVillageDelimiter`.
3. Fix the docstring: remove "tab-separated", update the format description to match the actual comma-separated layout.

### Tests

New file `internal/client/parser/map_test.go`:

- `TestParseMapVillages_ParsedCorrectly`: load `testdata/map_village.txt`, assert result is non-empty and the first entry matches the known first line (`id=1, name="chantika's dorp", x=492, y=444, playerID=487856368, points=5063`).
- `TestParseMapVillages_BarbarianHasZeroPlayerID`: assert entry with `playerID=0` exists (line 2, "Barbarendorp").
