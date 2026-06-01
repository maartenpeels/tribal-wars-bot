# Refactor Candidates

Deepening opportunities surfaced by architectural review. Each entry uses consistent vocabulary:
**module** (anything with an interface and implementation), **interface** (everything a caller must know),
**seam** (where an interface lives), **depth** (leverage at the interface), **locality** (change concentrated
in one place), **leverage** (capability per unit of interface learned).

---

## 1. (DONE) FarmAction ↔ TroopsAction — leaky seam exposing staging internals

**Files:** `internal/actions/farming.go`, `internal/actions/troops.go`

**Problem:** `FarmAction` takes a `*TroopsAction` as a constructor argument solely to call
`ActiveFarmTemplates(village)`. This method exposes the concept of troop progression stages — a concern
that belongs entirely inside the troops module — across a cross-action seam. Delete `ActiveFarmTemplates`
from TroopsAction's interface and the staging knowledge reappears inside FarmAction. The seam is shallow
and leaky.

**Solution:** Replace the `*TroopsAction` dependency with a small interface:

```go
type FarmTemplateSource interface {
    ActiveFarmTemplates(village *game.Village) []map[string]int
}
```

`TroopsAction` satisfies it, but `FarmAction` no longer knows it exists. The staging logic stays local
to the troops module.

**Benefits:**
- *Locality* — staging rules live in one place; changing progression stages requires no edits to farming.
- *Leverage* — `FarmAction` becomes testable in isolation by supplying a fake `FarmTemplateSource`.
  Currently any test of `FarmAction` drags in `TroopsAction`'s template loading and stage machinery.

---

## 2. (DONE) Village JSON serialization scattered across three modules

**Files:** `internal/engine/engine.go` (`persistVillage`), `internal/engine/discovery.go` (`Sync`),
`internal/engine/mapdiscovery.go`

**Problem:** The pattern `json.Marshal(v.Buildings)` / `json.Marshal(v.Units)` → `storage.Village{Buildings: string(b), Units: string(u)}` appears three times across two engine files. The storage module's interface accepts raw JSON strings, so every caller must know the serialization contract. Apply the deletion test: delete one of these marshaling sites and the same bug reappears in the other two places.

**Solution:** Deepen the `VillageRepository` interface. Add:

```go
func (r *VillageRepository) UpsertFromGame(v *game.Village) error
```

This method takes a `*game.Village` directly and owns the JSON serialization internally. Callers pass
domain types; the storage module hides the wire format entirely behind its seam.

**Benefits:**
- *Locality* — serialization lives in one place; a format change is a single edit.
- *Leverage* — callers shed the `encoding/json` import and the error-ignoring pattern
  (`buildings, _ := json.Marshal(...)`). The repository's interface shrinks.

---

## 3. (DONE) Scheduler re-scheduling — unbounded goroutine spawning

**Files:** `internal/scheduler/scheduler.go`

**Problem:** After every completed action, `execute()` spawns a goroutine that sleeps for the delay
duration then re-enqueues the task. With N villages × M actions running concurrently, there are N×M
goroutines sleeping at any time, growing as villages are discovered. There is no upper bound, no
visibility into pending work, and no clean shutdown path.

**Solution:** Replace goroutine-per-task with a min-heap timer queue inside the scheduler. After an
action completes, insert `(task, resumeAt)` into the heap. A single internal goroutine watches the
heap's minimum and wakes at `time.Until(heap.Min().resumeAt)`. One goroutine manages all delays.

```go
type pendingTask struct {
    task     Task
    resumeAt time.Time
}
// heap.Interface on []pendingTask ordered by resumeAt
```

**Benefits:**
- *Locality* — all scheduling state is inside the scheduler; nothing leaks out as goroutines.
- *Leverage* — the scheduler's external interface stays unchanged (`Enqueue`/`Run`), but the
  implementation becomes auditable: dump the heap to see every pending action and its resume time,
  directly useful for the TUI dashboard's timer display.

---

## 4. (DONE) Three-goroutine event bus wired by hand in main.go

**Files:** `cmd/twb/main.go`, `internal/ui/messages.go`, `internal/engine/engine.go`

**Problem:** `main.go` starts three separate goroutines forwarding events to the TUI: one for
`sched.Events()` → `EngineEventMsg`, one for `eng.Updates()` → `VillagesUpdatedMsg`, one for
`logCh` → `LogEntryMsg`. The seam for "events reach the TUI" is hypothetical — there is no shared
abstraction, just three hand-written fan-in loops. Delete any one and the TUI silently loses a class
of updates.

**Solution:** Introduce a `Dispatcher` module:

```go
type Dispatcher struct {
    events   <-chan scheduler.Event
    villages <-chan []*game.Village
    logs     <-chan views.LogEntry
}

func (d *Dispatcher) Run(ctx context.Context, p *tea.Program)
```

`main.go` constructs the dispatcher and calls `dispatcher.Run(ctx, p)`. Each source's forwarding
logic and TUI message mapping lives inside `Dispatcher`.

**Benefits:**
- *Locality* — all event-to-TUI mapping lives in one place.
- *Leverage* — adding a new event source (e.g. an auth-expiry channel) is one edit inside the
  dispatcher, not a new goroutine in `main.go`. The dispatcher becomes the single test surface for
  "engine events produce the right TUI messages".

---

## 5. `ExtractUnits` stub + map parser format mismatch

**Files:** `internal/client/parser/gamedata.go` (`ExtractUnits`), `internal/client/parser/map.go`

**Problem:** `ExtractUnits` is declared, imported, and called by `ParseVillage`, but always returns
an empty map — so no action ever sees actual unit counts at home. The scavenge and recruit actions
make decisions without real unit data. Additionally, `ParseMapVillages` has a docstring saying the
format is tab-separated while the code splits on commas — indicating the actual wire format was never
verified against a real response.

**Solution:**
- Implement `ExtractUnits` properly using the `unit_managers.units` JS variable already identified in
  the codebase. The regex and nested JSON structure are partially drafted; the stub just needs to be
  completed and covered by a test using `testdata/village.html`.
- Verify the actual `/map/village.txt` delimiter against a captured response, fix the parser, and
  name the delimiter as a constant with a comment citing the source.

**Benefits:**
- *Locality* — parser correctness bugs surface at the parser's test boundary, not silently at action
  runtime when unit counts are always zero.
- *Leverage* — once `ExtractUnits` works, `ScavengeAction` and `TroopsAction` gain accurate idle-unit
  data with zero additional changes to either action.
