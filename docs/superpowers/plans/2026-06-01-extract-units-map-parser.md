# ExtractUnits + Map Parser Fix Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implement `ExtractUnits` to parse real unit counts from `screen=place&mode=units`, and fix the incorrect docstring on `ParseMapVillages`.

**Architecture:** `ExtractUnits` moves from a stub in `gamedata.go` to a real implementation in a new `place.go`, parsing the `#units_home` table's "Uit dit dorp" row via two compiled regexes. The map parser fix is a docstring-only change. Both parts get new test files using real captured HTML/text testdata.

**Tech Stack:** Go, `regexp`, `strconv`, `testify/assert`, `testify/require`

---

## File Map

| Action | Path | Responsibility |
|--------|------|----------------|
| Create | `internal/client/parser/place.go` | `ExtractUnits` — parses `screen=place&mode=units` |
| Create | `internal/client/parser/place_test.go` | Tests for `ExtractUnits` |
| Modify | `internal/client/parser/gamedata.go` | Remove stub `ExtractUnits` function |
| Modify | `internal/client/parser/map.go` | Fix docstring on `ParseMapVillages` |
| Create | `internal/client/parser/map_test.go` | Tests for `ParseMapVillages` |

Testdata already present: `testdata/units.html`, `testdata/map_village.txt`

---

## Task 1: Implement ExtractUnits in place.go (TDD)

**Files:**
- Create: `internal/client/parser/place_test.go`
- Create: `internal/client/parser/place.go`

- [ ] **Step 1: Write the failing tests**

Create `internal/client/parser/place_test.go`:

```go
package parser_test

import (
	"os"
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractUnits_ReturnsHomeUnits(t *testing.T) {
	html, err := os.ReadFile("testdata/units.html")
	require.NoError(t, err)

	units, err := parser.ExtractUnits(string(html))
	require.NoError(t, err)

	assert.Equal(t, 11, units["spear"])
	assert.Equal(t, 10, units["sword"])
	assert.Equal(t, 1, units["knight"])
	assert.Equal(t, 0, units["axe"])
}

func TestExtractUnits_EmptyOnUnrelatedPage(t *testing.T) {
	html, err := os.ReadFile("testdata/village.html")
	require.NoError(t, err)

	units, err := parser.ExtractUnits(string(html))
	require.NoError(t, err)
	assert.Empty(t, units)
}
```

- [ ] **Step 2: Run tests to confirm they fail**

```bash
go test ./internal/client/parser/... -run TestExtractUnits -v
```

Expected: both tests compile but `TestExtractUnits_ReturnsHomeUnits` fails because the stub always returns empty. `TestExtractUnits_EmptyOnUnrelatedPage` passes (stub already returns empty).

- [ ] **Step 3: Create place.go with the real implementation**

Create `internal/client/parser/place.go`:

```go
package parser

import (
	"regexp"
	"strconv"
)

var reUitDitDorpRow = regexp.MustCompile(`(?s)>Uit dit dorp<.*?</tr>`)
var reUnitCount = regexp.MustCompile(`data-unit-count="(\d+)" class='unit-item unit-item-([^'\s]+)`)

// ExtractUnits parses own troops at home from the screen=place&mode=units HTML.
// Returns a map of unit name → quantity at home. Returns empty map (not an error)
// when the page does not contain the units table.
func ExtractUnits(html string) (map[string]int, error) {
	row := reUitDitDorpRow.FindString(html)
	if row == "" {
		return map[string]int{}, nil
	}
	matches := reUnitCount.FindAllStringSubmatch(row, -1)
	out := make(map[string]int, len(matches))
	for _, m := range matches {
		count, _ := strconv.Atoi(m[1])
		out[m[2]] = count
	}
	return out, nil
}
```

- [ ] **Step 4: Remove the stub from gamedata.go**

In `internal/client/parser/gamedata.go`, delete these lines (the stub and its comment):

```go
// ExtractUnits parses the home unit counts from page HTML.
// Returns a map of unit name → quantity at home. Returns empty map if not found.
func ExtractUnits(html string) (map[string]int, error) {
	return map[string]int{}, nil
}
```

- [ ] **Step 5: Run all parser tests to confirm everything passes**

```bash
go test ./internal/client/parser/... -v
```

Expected: all tests pass, including the two new `TestExtractUnits_*` tests and all pre-existing tests (`TestExtractGameData`, `TestExtractBuildings`, `TestParseVillage`, etc.).

- [ ] **Step 6: Commit**

```bash
git add internal/client/parser/place.go internal/client/parser/place_test.go internal/client/parser/gamedata.go
git commit -m "feat: implement ExtractUnits from screen=place&mode=units"
```

---

## Task 2: Fix ParseMapVillages docstring and add tests (TDD)

**Files:**
- Create: `internal/client/parser/map_test.go`
- Modify: `internal/client/parser/map.go`

- [ ] **Step 1: Write the failing tests**

Create `internal/client/parser/map_test.go`:

```go
package parser_test

import (
	"os"
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseMapVillages_ParsedCorrectly(t *testing.T) {
	body, err := os.ReadFile("testdata/map_village.txt")
	require.NoError(t, err)

	villages, err := parser.ParseMapVillages(string(body))
	require.NoError(t, err)
	require.NotEmpty(t, villages)

	first := villages[0]
	assert.Equal(t, int64(1), first.ID)
	assert.Equal(t, "chantika's dorp", first.Name)
	assert.Equal(t, 492, first.X)
	assert.Equal(t, 444, first.Y)
	assert.Equal(t, int64(487856368), first.PlayerID)
	assert.Equal(t, 5063, first.Points)
}

func TestParseMapVillages_BarbarianHasZeroPlayerID(t *testing.T) {
	body, err := os.ReadFile("testdata/map_village.txt")
	require.NoError(t, err)

	villages, err := parser.ParseMapVillages(string(body))
	require.NoError(t, err)

	var found bool
	for _, v := range villages {
		if v.PlayerID == 0 {
			found = true
			break
		}
	}
	assert.True(t, found, "expected at least one barbarian village (playerID=0)")
}
```

- [ ] **Step 2: Run tests to confirm they pass already**

```bash
go test ./internal/client/parser/... -run TestParseMapVillages -v
```

Expected: both tests pass — the parser is already correct. This confirms the bug is only in the docstring.

- [ ] **Step 3: Fix the docstring in map.go**

In `internal/client/parser/map.go`, replace the two comment lines above `ParseMapVillages`:

Old:
```go
// ParseMapVillages parses the tab-separated /map/village.txt response.
// Format per line: id \t name \t x \t y \t player_id \t points \t rank
```

New:
```go
// ParseMapVillages parses the comma-separated /map/village.txt response.
// Format per line: id,name,x,y,player_id,points,rank
```

- [ ] **Step 4: Run all parser tests one final time**

```bash
go test ./internal/client/parser/... -v
```

Expected: all tests pass.

- [ ] **Step 5: Commit**

```bash
git add internal/client/parser/map_test.go internal/client/parser/map.go
git commit -m "fix: correct ParseMapVillages docstring; add map parser tests"
```
