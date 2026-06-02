# Research & Leveling Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Automatically research and level units at the smith inline during the troops recruit cycle, driven by an optional `upgrades` field in the troop stage template.

**Architecture:** A new `ParseSmithData` parser extracts `BuildingSmith.techs` from the smith screen HTML. `TroopsAction.Run()` gains a research pre-pass: when the active stage has `upgrades`, it fetches the smith page, fires one research POST if the smith is free and a unit needs leveling, then proceeds with recruiting — skipping units that haven't been researched yet.

**Tech Stack:** Go 1.23, `regexp`, `encoding/json`, `net/url`, `testify`

---

## File Map

| File | Action | Purpose |
|------|--------|---------|
| `internal/client/parser/smith.go` | Create | Parse `BuildingSmith.techs` JS variable |
| `internal/client/parser/smith_test.go` | Create | Tests for smith parser |
| `internal/client/parser/testdata/smith.html` | Create | Fixture HTML for smith parser tests |
| `internal/actions/troops.go` | Modify | Add `Upgrades` to `troopStage`; add research pre-pass in `Run()` |

---

## Task 1: Smith page parser

**Files:**
- Create: `internal/client/parser/smith.go`
- Create: `internal/client/parser/testdata/smith.html`
- Create: `internal/client/parser/smith_test.go`

- [ ] **Step 1.1: Create the smith fixture HTML**

Create `internal/client/parser/testdata/smith.html`:

```html
<html>
<body>
<script>
BuildingSmith.techs = {"available":{"spear":{"level":2,"can_research":false,"research_time":"0:10:00"},"sword":{"level":0,"can_research":true,"research_time":"0:30:00"},"axe":{"level":0,"can_research":true,"research_time":"0:25:00"}}};
</script>
</body>
</html>
```

- [ ] **Step 1.2: Write the failing tests**

Create `internal/client/parser/smith_test.go`:

```go
package parser_test

import (
	"os"
	"testing"
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseSmithData(t *testing.T) {
	html, err := os.ReadFile("testdata/smith.html")
	require.NoError(t, err)

	data := parser.ParseSmithData(string(html))
	require.NotNil(t, data)

	spear, ok := data["spear"]
	require.True(t, ok, "spear should be present")
	assert.Equal(t, 2, spear.Level)
	assert.False(t, spear.CanResearch)
	assert.Equal(t, 10*time.Minute, spear.ResearchTime)

	sword, ok := data["sword"]
	require.True(t, ok, "sword should be present")
	assert.Equal(t, 0, sword.Level)
	assert.True(t, sword.CanResearch)
	assert.Equal(t, 30*time.Minute, sword.ResearchTime)

	axe, ok := data["axe"]
	require.True(t, ok, "axe should be present")
	assert.Equal(t, 0, axe.Level)
	assert.True(t, axe.CanResearch)
	assert.Equal(t, 25*time.Minute, axe.ResearchTime)
}

func TestParseSmithData_NoBlock_ReturnsNil(t *testing.T) {
	data := parser.ParseSmithData("<html><body>no smith here</body></html>")
	assert.Nil(t, data)
}
```

- [ ] **Step 1.3: Run the failing tests**

```bash
go test ./internal/client/parser/... -run TestParseSmithData -v
```

Expected: FAIL with `undefined: parser.ParseSmithData`

- [ ] **Step 1.4: Implement `smith.go`**

Create `internal/client/parser/smith.go`:

```go
package parser

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var reSmithTechs = regexp.MustCompile(`(?s)BuildingSmith\.techs = (\{.+?\});`)

// SmithUnit holds the research state for a single unit type at the smith.
type SmithUnit struct {
	Level        int
	CanResearch  bool
	ResearchTime time.Duration
}

type rawSmithUnit struct {
	Level        int    `json:"level"`
	CanResearch  bool   `json:"can_research"`
	ResearchTime string `json:"research_time"`
}

type rawSmithData struct {
	Available map[string]rawSmithUnit `json:"available"`
}

// ParseSmithData extracts per-unit research state from the smith screen HTML.
// Returns nil if the BuildingSmith.techs block is absent (smith not built yet).
func ParseSmithData(html string) map[string]SmithUnit {
	m := reSmithTechs.FindStringSubmatch(html)
	if len(m) < 2 {
		return nil
	}
	var raw rawSmithData
	if err := json.Unmarshal([]byte(m[1]), &raw); err != nil {
		return nil
	}
	out := make(map[string]SmithUnit, len(raw.Available))
	for unit, u := range raw.Available {
		out[unit] = SmithUnit{
			Level:        u.Level,
			CanResearch:  u.CanResearch,
			ResearchTime: parseResearchTime(u.ResearchTime),
		}
	}
	return out
}

// parseResearchTime converts "H:MM:SS" to a time.Duration.
func parseResearchTime(s string) time.Duration {
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return 0
	}
	h, _ := strconv.Atoi(parts[0])
	m, _ := strconv.Atoi(parts[1])
	sec, _ := strconv.Atoi(parts[2])
	return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(sec)*time.Second
}
```

- [ ] **Step 1.5: Run the tests to verify they pass**

```bash
go test ./internal/client/parser/... -run TestParseSmithData -v
```

Expected: PASS (2 tests)

- [ ] **Step 1.6: Commit**

```bash
git add internal/client/parser/smith.go internal/client/parser/smith_test.go internal/client/parser/testdata/smith.html
git commit -m "feat(parser): add smith page parser for research state"
```

---

## Task 2: Add `Upgrades` to `troopStage` and research pre-pass

**Files:**
- Modify: `internal/actions/troops.go` (lines 51-56 for struct, lines 83-209 for Run)

- [ ] **Step 2.1: Add `Upgrades` to `troopStage`**

In `internal/actions/troops.go`, replace the `troopStage` struct (lines 51-56):

```go
// before
type troopStage struct {
	Building string                    `json:"building"`
	Level    int                       `json:"level"`
	Build    map[string]map[string]int `json:"build"` // screen → unit → target count
	Farm     FarmTemplates             `json:"farm"`
}
```

```go
// after
type troopStage struct {
	Building string                    `json:"building"`
	Level    int                       `json:"level"`
	Upgrades map[string]int            `json:"upgrades"` // unit → target smith level
	Build    map[string]map[string]int `json:"build"`    // screen → unit → target count
	Farm     FarmTemplates             `json:"farm"`
}
```

- [ ] **Step 2.2: Replace `Run()` with the research-aware version**

Replace the entire `Run()` method in `internal/actions/troops.go` (lines 83-209) with:

```go
func (a *TroopsAction) Run(_ context.Context, village *game.Village) (Result, error) {
	stage := a.activeStage(village)
	if stage == nil {
		return Result{Success: true, NextRun: a.fallback, Message: "no stage unlocked yet"}, nil
	}

	var smithData map[string]parser.SmithUnit

	if len(stage.Upgrades) > 0 {
		smithBody, err := a.client.Get(fmt.Sprintf("/game.php?village=%d&screen=smith", village.ID))
		if err != nil {
			slog.Warn("troops: fetch smith failed", "village", village.Name, "err", err)
		} else {
			smithData = parser.ParseSmithData(smithBody)
			if smithData == nil {
				slog.Warn("troops: smith not built yet or data missing", "village", village.Name)
			}

			if parser.ExtractNextTimer(smithBody) == 0 && smithData != nil {
				for unit, targetLevel := range stage.Upgrades {
					u, ok := smithData[unit]
					if !ok {
						continue
					}
					if u.Level < targetLevel && u.CanResearch {
						postURL := fmt.Sprintf("/game.php?village=%d&screen=smith&ajaxaction=research", village.ID)
						data := url.Values{}
						data.Set("tech_id", unit)
						data.Set("source", strconv.FormatInt(village.ID, 10))
						data.Set("h", a.client.LastH())
						resp, err := a.client.PostAjax(postURL, data)
						if err != nil {
							slog.Warn("troops: research POST failed", "village", village.Name, "unit", unit, "err", err)
						} else if errMsg := parser.ExtractServerError(resp); errMsg != "" {
							slog.Warn("troops: research rejected", "village", village.Name, "unit", unit, "error", errMsg)
						} else {
							slog.Info("troops: started research/leveling", "village", village.Name, "unit", unit, "from", u.Level, "to", targetLevel)
						}
						break // one research at a time
					}
				}
			}
		}
	}

	var minNext time.Duration
	var msgs []string

	for screen, targets := range stage.Build {
		reqBuilding := screenBuilding[screen]
		if reqBuilding == "" {
			reqBuilding = screen
		}
		if village.Buildings[reqBuilding] == 0 {
			continue
		}

		body, err := a.client.Get(fmt.Sprintf("/game.php?village=%d&screen=%s", village.ID, screen))
		if err != nil {
			slog.Warn("troops: fetch screen failed", "screen", screen, "err", err)
			continue
		}

		parser.TryUpdateVillage(body, village)

		if home, total := parser.ExtractTrainUnitHomeAndTotal(body); len(home) > 0 {
			if village.Units == nil {
				village.Units = make(map[string]int)
			}
			if village.UnitsTotal == nil {
				village.UnitsTotal = make(map[string]int)
			}
			for unit, count := range home {
				village.Units[unit] = count
			}
			for unit, count := range total {
				if count > village.UnitsTotal[unit] {
					village.UnitsTotal[unit] = count
				}
			}
		}

		needed := troopsNeeded(village.UnitsTotal, targets)

		// Skip units that are in upgrades but not yet researched at the smith.
		if smithData != nil {
			for unit := range needed {
				if stage.Upgrades[unit] > 0 {
					if u, ok := smithData[unit]; ok && u.Level == 0 {
						delete(needed, unit)
						slog.Debug("troops: skipping unresearched unit", "village", village.Name, "unit", unit)
					}
				}
			}
		}

		slog.Debug("troops: screen data", "village", village.Name, "screen", screen,
			"unit_totals", village.UnitsTotal, "needed", needed)

		if len(needed) == 0 {
			slog.Debug("troops: targets already met", "village", village.Name, "screen", screen)
			continue
		}

		capacity := parser.ExtractTrainCapacity(body)
		slog.Debug("troops: capacity", "village", village.Name, "screen", screen, "capacity", capacity)

		postMode := screenMode[screen]
		if postMode == "" {
			postMode = screen
		}
		postURL := fmt.Sprintf("/game.php?village=%d&screen=%s&ajaxaction=train&mode=%s", village.ID, screen, postMode)

		queued := 0
		for unit, count := range needed {
			canQueue := min(count, capacity[unit])
			if canQueue <= 0 {
				slog.Debug("troops: cannot afford unit", "village", village.Name, "unit", unit, "needed", count, "capacity", capacity[unit])
				continue
			}

			data := url.Values{}
			data.Set("units["+unit+"]", strconv.Itoa(canQueue))
			data.Set("h", a.client.LastH())

			slog.Debug("troops: sending train POST", "village", village.Name, "url", postURL, "unit", unit, "count", canQueue)

			resp, err := a.client.PostAjax(postURL, data)
			if err != nil {
				slog.Warn("troops: train request failed", "village", village.Name, "unit", unit, "err", err)
				continue
			}

			slog.Debug("troops: train response", "village", village.Name, "unit", unit, "response", truncate(resp, 300))

			if errMsg := parser.ExtractServerError(resp); errMsg != "" {
				slog.Warn("troops: server rejected training", "village", village.Name, "unit", unit, "error", errMsg)
				msgs = append(msgs, fmt.Sprintf("%s %s failed: %s", screen, unit, errMsg))
				continue
			}

			if village.UnitsTotal == nil {
				village.UnitsTotal = make(map[string]int)
			}
			village.UnitsTotal[unit] += canQueue
			queued++

			next := parser.ExtractNextTimer(resp)
			if next == 0 {
				next = a.fallback
			}
			if minNext == 0 || next < minNext {
				minNext = next
			}
			msgs = append(msgs, fmt.Sprintf("%s: %dx%s", screen, canQueue, unit))
		}
		if queued == 0 {
			msgs = append(msgs, fmt.Sprintf("%s: need troops, waiting for resources", screen))
		}
	}

	if minNext == 0 {
		minNext = a.fallback
	}
	msg := "targets met"
	if len(msgs) > 0 {
		msg = strings.Join(msgs, "; ")
	}
	return Result{Success: true, Message: msg, NextRun: minNext + 5*time.Second}, nil
}
```

- [ ] **Step 2.3: Verify the build compiles**

```bash
go build ./...
```

Expected: no errors

- [ ] **Step 2.4: Run all tests**

```bash
go test ./...
```

Expected: all pass (parser tests + farming action test)

- [ ] **Step 2.5: Commit**

```bash
git add internal/actions/troops.go
git commit -m "feat(troops): research and level units at smith before recruiting"
```

---

## Verification

After both tasks are committed, do a final check:

```bash
go test ./... && go vet ./...
```

Both should exit 0 with no output beyond test results.
