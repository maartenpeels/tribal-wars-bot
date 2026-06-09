# Farming Report Feedback Design

**Date:** 2026-06-09  
**Status:** Approved

## Goal

Improve farming by parsing battle reports to track loot yield and own losses per target, then use that history to prioritise attacks — highest-value, most-overdue targets first — without ever hard-skipping a target.

---

## Data Model

### New table: `FarmReport`

```go
type FarmReport struct {
    gorm.Model
    TargetGameID int64     `gorm:"index"`
    ReportID     int64     `gorm:"uniqueIndex"` // game report ID — prevents duplicate parsing
    ReportedAt   time.Time
    LootWood     int
    LootClay     int
    LootIron     int
    OwnSent      int
    OwnLost      int
    HasDefenders bool      // true if any defender units survived
}
```

`LossRate` is derived at query time (`OwnLost / OwnSent`) rather than stored.  
`ReportID` unique index prevents re-parsing the same report on repeated sync cycles.

### New repository: `FarmReportRepository`

- `Insert(r *FarmReport) error`
- `LatestForTarget(gameID int64, limit int) ([]FarmReport, error)`
- `DeleteOlderThan(cutoff time.Time) error`

---

## ReportSyncAction

Not a scheduler `Action` — the `Action` interface is per-village, but report syncing is global. Instead, `ReportSyncAction` is wired into the engine as a periodic call alongside `syncMap`, running on its own ticker (default 15 min, configurable). The engine calls `reportSync.Sync()` — no village argument needed.

### Steps

1. Fetch `/game.php?screen=report&mode=attack` — attack report list page.
2. Parse list: extract report ID, target village game ID, timestamp per row (`ParseReportList`).
3. Filter to reports whose `TargetGameID` exists in `FarmTarget` (ignores PvP, support reports).
4. Skip any `ReportID` already present in `FarmReport` (unique index check before fetching).
5. For each new report, fetch `/game.php?screen=report&view=<reportID>` and parse:
   - Loot: wood/clay/iron from `attack_results` table.
   - Own units: sent + lost from `attack_info_att` table.
   - Defenders: non-zero survivors in `attack_info_def` → `HasDefenders = true`.
6. Insert `FarmReport` row.
7. If `OwnLost/OwnSent > 0.05` for this report, call `BlockTarget` on the farm target (24h block, existing mechanism).

### New parser functions

- `ParseReportList(html string) []ReportSummary` — extracts `{ReportID, TargetGameID, ReportedAt}` rows.
- `ParseReport(html string) ReportDetail` — extracts loot, own sent/lost, defender survivors.

---

## FarmAction Changes

### Loot tier derivation

Query last N reports (`report_lookback`, default 5) per target from `FarmReportRepository`.  
Compute average total loot (`wood + clay + iron`):

| Tier   | Condition                                  |
|--------|--------------------------------------------|
| high   | avg loot ≥ `loot_high_threshold` (default 500) |
| low    | avg loot < `loot_low_threshold` (default 100) or no reports yet |
| normal | everything else                            |

### Sorting

For each target compute:

```
nextAvailable = LastAttacked + (cooldown × tierMultiplier)
```

| Tier   | Multiplier (default) |
|--------|----------------------|
| high   | 0.5×                 |
| normal | 1.0×                 |
| low    | 2.0×                 |

Sort all targets ascending by `nextAvailable` — most overdue first.  
Take first `maxTargets`. **No targets are ever hard-skipped** (blocked targets are already excluded by the existing `BlockedAt` filter in the repository).

### Removed

- Distance-based sort (`sortByDistance`) — replaced by `nextAvailable` sort.
- Cooldown-based filter (the `time.Since(LastAttacked) > cooldown` guard) — redundant; sorting handles ordering without exclusion.

---

## Config Changes

New fields under `[farming]` in `config.example.toml`:

```toml
[farming]
report_sync_minutes      = 15
report_lookback          = 5
loot_high_threshold      = 500
loot_low_threshold       = 100
cooldown_high_multiplier = 0.5
cooldown_low_multiplier  = 2.0
```

Existing fields (`radius`, `min_points`, `max_points`, `max_targets`, `cooldown_minutes`) unchanged.

---

## Files Touched

| File | Change |
|------|--------|
| `internal/storage/models.go` | Add `FarmReport` struct |
| `internal/storage/db.go` | Auto-migrate `FarmReport` |
| `internal/storage/repositories/farmreport.go` | New `FarmReportRepository` |
| `internal/client/parser/report.go` | New `ParseReportList`, `ParseReport` |
| `internal/client/parser/report_test.go` | Parser unit tests |
| `internal/actions/reportsync.go` | New `ReportSyncAction` |
| `internal/actions/reportsync_test.go` | Action unit tests |
| `internal/actions/farming.go` | Replace sort + cooldown filter with tier-based `nextAvailable` sort |
| `internal/actions/farming_test.go` | Update + extend tests |
| `internal/engine/engine.go` | Add `ReportSyncAction` ticker alongside `syncMap` |
| `config/config.example.toml` | Add new `[farming]` fields |
| `internal/config/config.go` | Add new config fields to struct |
