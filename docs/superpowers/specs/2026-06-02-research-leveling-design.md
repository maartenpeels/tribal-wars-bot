# Research & Leveling Design

**Date:** 2026-06-02

## Goal

Automatically research and level units at the smith as part of the `TroopsAction` recruit cycle, following the Python TWB reference implementation.

## Template Format

Add an optional `upgrades` field to troop stages in the troops JSON template. Each key is a unit name; each value is the desired smith level. Stages without `upgrades` are unaffected.

```json
{
  "building": "smith",
  "level": 3,
  "upgrades": {
    "axe": 1,
    "sword": 2
  },
  "build": {
    "barracks": { "axe": 20, "sword": 30 }
  },
  "farm": { "axe": 5 }
}
```

`upgrades` accumulates across stages — the active stage (highest unlocked) determines which units to research and to what level.

## Architecture

No new action type, no new config section. Research runs inline inside `TroopsAction.Run()` as a pre-pass before the existing recruit loop.

### New: `internal/client/parser/smith.go`

Parses the smith screen HTML.

```go
type SmithUnit struct {
    Level       int
    CanResearch bool
}

// ParseSmithData extracts per-unit research state from the smith screen HTML.
// Returns nil if the BuildingSmith.techs block is absent (smith not built).
func ParseSmithData(body []byte) map[string]SmithUnit
```

Implementation extracts the `BuildingSmith.techs = {...};` JS variable via regex, then JSON-unmarshals into `map[string]SmithUnit`. Uses `ExtractNextTimer` to detect an in-progress research.

### Changes to `internal/actions/troops.go`

`troopStage` gains an optional field:

```go
type troopStage struct {
    Building string                    `json:"building"`
    Level    int                       `json:"level"`
    Upgrades map[string]int            `json:"upgrades"` // unit → target smith level
    Build    map[string]map[string]int `json:"build"`
    Farm     FarmTemplates             `json:"farm"`
}
```

## Research Flow in `TroopsAction.Run()`

```
stage = activeStage(village)
if stage == nil → return fallback

smithData = nil

if stage.Upgrades != nil:
    smithBody = GET /game.php?village=X&screen=smith
    smithData  = ParseSmithData(smithBody)

    if ExtractNextTimer(smithBody) == 0 && smithData != nil:
        // smith is free — attempt one research
        for unit, targetLevel in stage.Upgrades:
            if smithData[unit].Level < targetLevel && smithData[unit].CanResearch:
                POST action=research, screen=smith, tech_id=unit
                break   // one research at a time

// existing recruit loop
for screen, targets in stage.Build:
    ... existing logic ...
    // skip units that need research but aren't researched yet
    if smithData != nil && stage.Upgrades[unit] > 0 && smithData[unit].Level == 0:
        skip unit

NextRun = normal troop timer logic (unchanged)
```

Key behaviours:
- If smith is busy (timer > 0): skip research attempt, still recruit what is possible.
- If smith is not built (`smithData == nil`): log a warning, skip research, still recruit.
- Units at smith level 0 (never researched) are skipped during the recruit loop.
- One research is fired per run; the next run picks up the next pending unit.

## No New Config Required

Research is driven entirely by the `upgrades` field in the existing troops template. The `basic.json` template has already been updated with `upgrades` entries following the Python TWB reference.

## Files Changed

| File | Change |
|------|--------|
| `internal/client/parser/smith.go` | New — parses `BuildingSmith.techs` JS variable |
| `internal/actions/troops.go` | Add `Upgrades` to `troopStage`; add research pre-pass in `Run()` |
| `templates/troops/basic.json` | Already updated by user with `upgrades` fields |
