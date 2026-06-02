# Dashboard Redesign

**Date:** 2026-06-01

## Goal

Improve the TUI dashboard with a split-pane layout: villages on the left, a narrow timers panel on the right. Add troop counts to village cards, move the last action into each village card, and group timers by village.

## Layout

Fixed split: the left side hosts village cards and fills all available terminal width minus 34 chars. The right panel is fixed at 32 chars wide with a 2-char divider (`│ `). Both sides scroll independently if content overflows vertically.

```
┌─ Tribal Wars Bot ─────────────────────────────┬────────────────────────┐
│                                               │ Timers                 │
│  ┌─ My Village (123|456) ─────────────────┐  │                        │
│  │ Wood: 5000  Stone: 3200  Iron: 1800    │  │ My Village             │
│  │ Pop:  120/200                          │  │   Train troops  0:05   │
│  │ Spear: 80/100  Axe: 20/50             │  │   Farm          ready  │
│  │ Last: Train troops — queued 10 spears  │  │                        │
│  └────────────────────────────────────────┘  │ Other Village          │
│                                               │   Farm          1:30   │
│  ┌─ Other Village (789|012) ──────────────┐  │                        │
│  │ ...                                    │  │                        │
│  └────────────────────────────────────────┘  │                        │
└───────────────────────────────────────────────┴────────────────────────┘
```

## Village Card

Each card renders the following sections in order:

1. **Header:** `Name (X|Y)` as the card's border title
2. **Resources:** `Wood: N  Stone: N  Iron: N` on one line
3. **Population:** `Pop: current/max`
4. **Troops:** non-zero units rendered as `UnitName: home/total` (e.g. `Spear: 80/100`), sorted alphabetically. Tokens are packed onto lines greedily to fill the card's inner width (separated by two spaces), but each token is always atomic — a token that doesn't fit on the current line starts a new line whole. Never split a token across lines. Uses `Village.Units` (home) and `Village.UnitsTotal` (total including on the move).
5. **Last action:** `Last: ActionName — Message` for that village specifically. Omitted if no action has occurred yet for this village.

The global "Last Action" header that currently appears above the village grid is removed entirely.

## Timers Panel

- Fixed width: 32 chars
- Header: `Timers` (styled, top of panel)
- Content: timers grouped by village. For each village that has at least one active timer:
  - Bold village name as a group header
  - Indented action rows beneath: `  ActionName   countdown` where countdown is `H:MM:SS` if ≥ 1 hour, `M:SS` if < 1 hour, or `ready` when the resume time has passed
- Villages with no active timers are omitted from the panel
- Groups separated by a blank line

## Data Model Changes

### `dashboard.go`

- `lastEvent *scheduler.Event` → `lastEvents map[int64]*scheduler.Event` (keyed by `VillageID`)
- `SetLastEvent(e scheduler.Event)` updates `lastEvents[e.VillageID]`
- Village card rendering reads `lastEvents[village.ID]` for the per-village last action line

### Timer grouping

The existing `map[string]timerEntry` (keyed by `"village/action"`) is sufficient. When rendering the timers panel, entries are grouped by village name and sorted by resume time within each group.

## Files Affected

- `internal/ui/views/dashboard.go` — all rendering and model changes
- No changes required to `app.go`, `messages.go`, `dispatcher.go`, or game types

## Out of Scope

- Scrolling within the left or right panel (can be added later if needed)
- Filtering which unit types are shown (all non-zero units are shown)
- Collapsible timers panel
