# Dashboard Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Redesign the TUI dashboard with a split-pane layout — village cards (with troop counts and per-village last action) on the left, timers grouped by village on the right.

**Architecture:** All changes are confined to `internal/ui/views/dashboard.go`. The data model gains per-village last-event tracking (`lastEvents map[int64]*scheduler.Event`). `View()` renders a side-by-side layout built with lipgloss width control and horizontal joining. A new `renderLeft()` helper drives the left pane; `renderTimersPanel()` replaces the old flat `renderTimers()`.

**Tech Stack:** Go 1.25.6, `github.com/charmbracelet/lipgloss` v1.1.0, `github.com/stretchr/testify` v1.11.1

---

## File Structure

- Modify: `internal/ui/views/dashboard.go` — all data model and rendering changes
- Create: `internal/ui/views/dashboard_test.go` — tests for all new and changed logic

---

### Task 1: Data model — per-village last events

Replace `lastEvent *scheduler.Event` with `lastEvents map[int64]*scheduler.Event`, keyed by `VillageID`.

**Files:**
- Modify: `internal/ui/views/dashboard.go`
- Create: `internal/ui/views/dashboard_test.go`

- [ ] **Step 1: Create the test file with failing tests**

```go
// internal/ui/views/dashboard_test.go
package views

import (
	"strings"
	"testing"
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/scheduler"
	"github.com/stretchr/testify/assert"
)

func TestSetLastEvent_PerVillage(t *testing.T) {
	m := NewDashboardModel()

	e1 := scheduler.Event{VillageID: 10, VillageName: "Alpha", ActionName: "Farm", Message: "sent 50 axes"}
	e2 := scheduler.Event{VillageID: 20, VillageName: "Beta", ActionName: "Train", Message: "queued 10 spears"}

	m = m.SetLastEvent(e1)
	m = m.SetLastEvent(e2)

	assert.NotNil(t, m.lastEvents[10])
	assert.Equal(t, "Farm", m.lastEvents[10].ActionName)
	assert.NotNil(t, m.lastEvents[20])
	assert.Equal(t, "Train", m.lastEvents[20].ActionName)
}

func TestSetLastEvent_UpdatesExisting(t *testing.T) {
	m := NewDashboardModel()

	m = m.SetLastEvent(scheduler.Event{VillageID: 10, ActionName: "Farm", Message: "first"})
	m = m.SetLastEvent(scheduler.Event{VillageID: 10, ActionName: "Train", Message: "second"})

	assert.Equal(t, "Train", m.lastEvents[10].ActionName)
}

func TestSetLastEvent_TimerStoredOnDelaying(t *testing.T) {
	m := NewDashboardModel()
	future := time.Now().Add(5 * time.Minute)

	m = m.SetLastEvent(scheduler.Event{
		Type:        scheduler.EventDelaying,
		VillageID:   10,
		VillageName: "Alpha",
		ActionName:  "Farm",
		ResumeAt:    future,
	})

	assert.Contains(t, m.timers, "Alpha/Farm")
	assert.Equal(t, future, m.timers["Alpha/Farm"].ResumeAt)
}
```

- [ ] **Step 2: Run tests to confirm they fail**

```bash
go test ./internal/ui/views/... -run TestSetLastEvent -v
```

Expected: compile error — `m.lastEvents` undefined.

- [ ] **Step 3: Update DashboardModel and SetLastEvent in dashboard.go**

Replace the struct definition:

```go
type DashboardModel struct {
	villages      []*game.Village
	lastEvents    map[int64]*scheduler.Event // key: VillageID
	timers        map[string]timerEntry      // key: "village/action"
	width, height int
}
```

Replace `SetLastEvent`:

```go
func (m DashboardModel) SetLastEvent(e scheduler.Event) DashboardModel {
	if m.lastEvents == nil {
		m.lastEvents = make(map[int64]*scheduler.Event)
	}
	m.lastEvents[e.VillageID] = &e
	if e.Type == scheduler.EventDelaying && e.VillageName != "" {
		if m.timers == nil {
			m.timers = make(map[string]timerEntry)
		}
		key := e.VillageName + "/" + e.ActionName
		m.timers[key] = timerEntry{
			VillageName: e.VillageName,
			ActionName:  e.ActionName,
			ResumeAt:    e.ResumeAt,
		}
	}
	return m
}
```

- [ ] **Step 4: Run tests to confirm they pass**

```bash
go test ./internal/ui/views/... -run TestSetLastEvent -v
```

Expected: PASS (3 tests).

- [ ] **Step 5: Commit**

```bash
git add internal/ui/views/dashboard.go internal/ui/views/dashboard_test.go
git commit -m "feat(dashboard): per-village last-event tracking via lastEvents map"
```

---

### Task 2: Village card — resources, population, and per-village last action

Rewrite `villageCard` to accept `innerWidth int` and render: resources, population, (troops stub), last action. Remove the global "Last action" line from `View()`.

**Files:**
- Modify: `internal/ui/views/dashboard.go`
- Modify: `internal/ui/views/dashboard_test.go`

- [ ] **Step 1: Add failing tests to dashboard_test.go**

```go
func TestVillageCard_ResourcesAndPop(t *testing.T) {
	m := NewDashboardModel()
	v := &game.Village{
		ID:         1,
		Name:       "Alpha",
		X:          123, Y: 456,
		Resources:  game.Resources{Wood: 5000, Stone: 3200, Iron: 1800},
		Population: 120, PopMax: 200,
		Units:      map[string]int{},
		UnitsTotal: map[string]int{},
	}

	card := m.villageCard(v, 40)

	assert.Contains(t, card, "Wood: 5000")
	assert.Contains(t, card, "Stone: 3200")
	assert.Contains(t, card, "Iron: 1800")
	assert.Contains(t, card, "Pop: 120/200")
}

func TestVillageCard_LastAction(t *testing.T) {
	m := NewDashboardModel().SetLastEvent(scheduler.Event{
		VillageID:  1,
		ActionName: "Train troops",
		Message:    "queued 10 spears",
	})
	v := &game.Village{
		ID:         1,
		Name:       "Alpha",
		X:          0, Y: 0,
		Resources:  game.Resources{},
		Units:      map[string]int{},
		UnitsTotal: map[string]int{},
	}

	card := m.villageCard(v, 40)

	assert.Contains(t, card, "Last: Train troops")
	assert.Contains(t, card, "queued 10 spears")
}

func TestVillageCard_NoLastActionWhenNone(t *testing.T) {
	m := NewDashboardModel()
	v := &game.Village{
		ID:         1,
		Name:       "Alpha",
		X:          0, Y: 0,
		Resources:  game.Resources{},
		Units:      map[string]int{},
		UnitsTotal: map[string]int{},
	}

	card := m.villageCard(v, 40)

	assert.NotContains(t, card, "Last:")
}
```

- [ ] **Step 2: Run tests to confirm they fail**

```bash
go test ./internal/ui/views/... -run TestVillageCard -v
```

Expected: compile error — `villageCard` wrong arity.

- [ ] **Step 3: Replace villageCard and add renderTroops stub in dashboard.go**

Replace the existing `villageCard` method:

```go
func (m DashboardModel) villageCard(v *game.Village, innerWidth int) string {
	var sb strings.Builder

	fmt.Fprintf(&sb, "Wood: %d  Stone: %d  Iron: %d\n", v.Resources.Wood, v.Resources.Stone, v.Resources.Iron)
	fmt.Fprintf(&sb, "Pop: %d/%d\n", v.Population, v.PopMax)

	if troops := renderTroops(v, innerWidth); troops != "" {
		sb.WriteString(troops + "\n")
	}

	if ev, ok := m.lastEvents[v.ID]; ok {
		fmt.Fprintf(&sb, "Last: %s — %s", ev.ActionName, ev.Message)
	}

	return sb.String()
}

func renderTroops(v *game.Village, innerWidth int) string {
	return "" // implemented in Task 3
}
```

- [ ] **Step 4: Update View() — remove global last action, fix villageCard call**

In the existing `View()`:

1. Remove the global last-action block entirely:

```go
// DELETE this entire block:
if m.lastEvent != nil {
    sb.WriteString(labelStyle.Render("Last action: "))
    fmt.Fprintf(&sb, "%s › %s — %s\n\n", m.lastEvent.VillageName, m.lastEvent.ActionName, m.lastEvent.Message)
}
```

2. Update the village card call to pass a temporary fixed width (replaced in Task 5):

```go
sb.WriteString(villageStyle.Render(m.villageCard(v, 40)) + "\n")
```

- [ ] **Step 5: Run tests to confirm they pass**

```bash
go test ./internal/ui/views/... -run TestVillageCard -v
```

Expected: PASS (3 tests).

- [ ] **Step 6: Confirm package builds**

```bash
go build ./...
```

Expected: no errors.

- [ ] **Step 7: Commit**

```bash
git add internal/ui/views/dashboard.go internal/ui/views/dashboard_test.go
git commit -m "feat(dashboard): village card shows resources, population, and per-village last action"
```

---

### Task 3: Village card — troop line packing

Implement `renderTroops`: collect non-zero units, sort alphabetically, pack `UnitName: home/total` tokens greedily onto lines.

**Files:**
- Modify: `internal/ui/views/dashboard.go`
- Modify: `internal/ui/views/dashboard_test.go`

- [ ] **Step 1: Add failing tests to dashboard_test.go**

```go
func TestRenderTroops_Empty(t *testing.T) {
	v := &game.Village{Units: map[string]int{}, UnitsTotal: map[string]int{}}
	assert.Equal(t, "", renderTroops(v, 40))
}

func TestRenderTroops_SingleToken(t *testing.T) {
	v := &game.Village{
		Units:      map[string]int{"Spear": 80},
		UnitsTotal: map[string]int{"Spear": 100},
	}
	assert.Equal(t, "Spear: 80/100", renderTroops(v, 40))
}

func TestRenderTroops_GreedyPacking(t *testing.T) {
	v := &game.Village{
		Units:      map[string]int{"Axe": 20, "Spear": 80},
		UnitsTotal: map[string]int{"Axe": 50, "Spear": 100},
	}
	// "Axe: 20/50" (10) + "  " (2) + "Spear: 80/100" (13) = 25 chars, fits in 40
	result := renderTroops(v, 40)
	assert.Equal(t, "Axe: 20/50  Spear: 80/100", result)
}

func TestRenderTroops_LineBreakWhenTooWide(t *testing.T) {
	v := &game.Village{
		Units:      map[string]int{"Axe": 20, "Spear": 80},
		UnitsTotal: map[string]int{"Axe": 50, "Spear": 100},
	}
	// width=10: "Axe: 20/50"=10 fits; "  Spear: 80/100" would need 15 more — new line
	result := renderTroops(v, 10)
	lines := strings.Split(result, "\n")
	assert.Len(t, lines, 2)
	assert.Equal(t, "Axe: 20/50", lines[0])
	assert.Equal(t, "Spear: 80/100", lines[1])
}

func TestRenderTroops_ZeroHomeButTotalNonZero(t *testing.T) {
	// Unit at home=0 but total>0 (all on the move) should still appear
	v := &game.Village{
		Units:      map[string]int{"Axe": 0},
		UnitsTotal: map[string]int{"Axe": 50},
	}
	assert.Contains(t, renderTroops(v, 40), "Axe: 0/50")
}

func TestRenderTroops_BothZeroOmitted(t *testing.T) {
	v := &game.Village{
		Units:      map[string]int{"Axe": 0, "Spear": 80},
		UnitsTotal: map[string]int{"Axe": 0, "Spear": 100},
	}
	result := renderTroops(v, 40)
	assert.NotContains(t, result, "Axe")
	assert.Contains(t, result, "Spear: 80/100")
}

func TestRenderTroops_AlphabeticOrder(t *testing.T) {
	v := &game.Village{
		Units:      map[string]int{"Spear": 80, "Axe": 20},
		UnitsTotal: map[string]int{"Spear": 100, "Axe": 50},
	}
	result := renderTroops(v, 40)
	assert.Greater(t, strings.Index(result, "Spear"), strings.Index(result, "Axe"))
}
```

- [ ] **Step 2: Run tests to confirm they fail**

```bash
go test ./internal/ui/views/... -run TestRenderTroops -v
```

Expected: FAIL — stub returns `""`.

- [ ] **Step 3: Replace the renderTroops stub in dashboard.go**

```go
func renderTroops(v *game.Village, innerWidth int) string {
	type token struct {
		name  string
		home  int
		total int
	}

	var tokens []token
	for name, home := range v.Units {
		total := v.UnitsTotal[name]
		if home > 0 || total > 0 {
			tokens = append(tokens, token{name, home, total})
		}
	}
	for name, total := range v.UnitsTotal {
		if _, seen := v.Units[name]; !seen && total > 0 {
			tokens = append(tokens, token{name, 0, total})
		}
	}

	if len(tokens) == 0 {
		return ""
	}

	sort.Slice(tokens, func(i, j int) bool {
		return tokens[i].name < tokens[j].name
	})

	var lines []string
	current := ""
	for _, t := range tokens {
		tok := fmt.Sprintf("%s: %d/%d", t.name, t.home, t.total)
		switch {
		case current == "":
			current = tok
		case len(current)+2+len(tok) <= innerWidth:
			current += "  " + tok
		default:
			lines = append(lines, current)
			current = tok
		}
	}
	if current != "" {
		lines = append(lines, current)
	}

	return strings.Join(lines, "\n")
}
```

- [ ] **Step 4: Run tests to confirm they pass**

```bash
go test ./internal/ui/views/... -run TestRenderTroops -v
```

Expected: PASS (7 tests).

- [ ] **Step 5: Commit**

```bash
git add internal/ui/views/dashboard.go internal/ui/views/dashboard_test.go
git commit -m "feat(dashboard): troop line packing in village card"
```

---

### Task 4: Timers panel — village grouping and countdown formatting

Add `formatCountdown` and rewrite the timers renderer as `renderTimersPanel` with per-village groups.

**Files:**
- Modify: `internal/ui/views/dashboard.go`
- Modify: `internal/ui/views/dashboard_test.go`

- [ ] **Step 1: Add failing tests to dashboard_test.go**

```go
func TestFormatCountdown_Ready(t *testing.T) {
	assert.Equal(t, "ready", formatCountdown(-time.Second))
	assert.Equal(t, "ready", formatCountdown(0))
}

func TestFormatCountdown_MinutesAndSeconds(t *testing.T) {
	assert.Equal(t, "1:30", formatCountdown(90*time.Second))
	assert.Equal(t, "0:05", formatCountdown(5*time.Second))
}

func TestFormatCountdown_HoursMinutesSeconds(t *testing.T) {
	assert.Equal(t, "1:30:00", formatCountdown(90*time.Minute))
	assert.Equal(t, "2:05:03", formatCountdown(2*time.Hour+5*time.Minute+3*time.Second))
}

func TestRenderTimersPanel_Header(t *testing.T) {
	m := NewDashboardModel()
	assert.Contains(t, m.renderTimersPanel(), "Timers")
}

func TestRenderTimersPanel_GroupedByVillage(t *testing.T) {
	m := NewDashboardModel()
	future := time.Now().Add(5 * time.Minute)

	m = m.SetLastEvent(scheduler.Event{Type: scheduler.EventDelaying, VillageID: 1,
		VillageName: "Alpha", ActionName: "Farm", ResumeAt: future})
	m = m.SetLastEvent(scheduler.Event{Type: scheduler.EventDelaying, VillageID: 1,
		VillageName: "Alpha", ActionName: "Train", ResumeAt: future.Add(time.Minute)})
	m = m.SetLastEvent(scheduler.Event{Type: scheduler.EventDelaying, VillageID: 2,
		VillageName: "Beta", ActionName: "Farm", ResumeAt: future})

	panel := m.renderTimersPanel()

	assert.Greater(t, strings.Index(panel, "Alpha"), -1)
	assert.Greater(t, strings.Index(panel, "Beta"), -1)
	assert.Contains(t, panel, "Farm")
	assert.Contains(t, panel, "Train")
}

func TestRenderTimersPanel_VillagesInAlphabeticOrder(t *testing.T) {
	m := NewDashboardModel()
	future := time.Now().Add(5 * time.Minute)

	m = m.SetLastEvent(scheduler.Event{Type: scheduler.EventDelaying, VillageID: 2,
		VillageName: "Zeta", ActionName: "Farm", ResumeAt: future})
	m = m.SetLastEvent(scheduler.Event{Type: scheduler.EventDelaying, VillageID: 1,
		VillageName: "Alpha", ActionName: "Farm", ResumeAt: future})

	panel := m.renderTimersPanel()

	assert.Greater(t, strings.Index(panel, "Zeta"), strings.Index(panel, "Alpha"))
}
```

- [ ] **Step 2: Run tests to confirm they fail**

```bash
go test ./internal/ui/views/... -run "TestFormatCountdown|TestRenderTimersPanel" -v
```

Expected: compile errors — `formatCountdown` and `renderTimersPanel` undefined.

- [ ] **Step 3: Add formatCountdown and renderTimersPanel to dashboard.go**

Add these two functions. Also delete the old `renderTimers` method.

```go
func formatCountdown(d time.Duration) string {
	if d <= 0 {
		return "ready"
	}
	d = d.Round(time.Second)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	if h >= 1 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", int(d.Minutes()), s)
}

func (m DashboardModel) renderTimersPanel() string {
	var sb strings.Builder
	sb.WriteString(headerStyle.Render("Timers") + "\n")

	if len(m.timers) == 0 {
		return sb.String()
	}

	type group struct{ entries []timerEntry }
	groups := make(map[string]*group)
	var villageOrder []string
	for _, t := range m.timers {
		if _, exists := groups[t.VillageName]; !exists {
			groups[t.VillageName] = &group{}
			villageOrder = append(villageOrder, t.VillageName)
		}
		groups[t.VillageName].entries = append(groups[t.VillageName].entries, t)
	}
	sort.Strings(villageOrder)

	now := time.Now()
	boldStyle := lipgloss.NewStyle().Bold(true)

	for i, vName := range villageOrder {
		if i > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(boldStyle.Render(vName) + "\n")

		g := groups[vName]
		sort.Slice(g.entries, func(a, b int) bool {
			return g.entries[a].ResumeAt.Before(g.entries[b].ResumeAt)
		})
		for _, t := range g.entries {
			fmt.Fprintf(&sb, "  %-20s %s\n", t.ActionName, formatCountdown(t.ResumeAt.Sub(now)))
		}
	}

	return sb.String()
}
```

- [ ] **Step 4: Update the call site in View()**

Replace the old `renderTimers` call:

```go
// Replace:
if len(m.timers) > 0 {
    sb.WriteString("\n" + m.renderTimers())
}
// With nothing — renderTimersPanel is called from View() in Task 5.
```

Remove that block entirely for now.

- [ ] **Step 5: Run tests to confirm they pass**

```bash
go test ./internal/ui/views/... -run "TestFormatCountdown|TestRenderTimersPanel" -v
```

Expected: PASS (7 tests).

- [ ] **Step 6: Confirm all existing tests still pass**

```bash
go test ./internal/ui/views/... -v
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add internal/ui/views/dashboard.go internal/ui/views/dashboard_test.go
git commit -m "feat(dashboard): timers panel grouped by village with H:MM:SS countdown"
```

---

### Task 5: Split-pane layout

Replace `View()` with the split-pane layout. Add `renderLeft()` which renders the header and village cards with proper widths passed into `villageCard`.

**Files:**
- Modify: `internal/ui/views/dashboard.go`
- Modify: `internal/ui/views/dashboard_test.go`

- [ ] **Step 1: Add failing tests to dashboard_test.go**

```go
func TestView_ContainsDivider(t *testing.T) {
	m := NewDashboardModel().SetSize(100, 40)
	m = m.SetVillages([]*game.Village{{
		ID: 1, Name: "Alpha", X: 1, Y: 2,
		Resources: game.Resources{Wood: 100, Stone: 200, Iron: 300},
		Units:     map[string]int{}, UnitsTotal: map[string]int{},
	}})
	assert.Contains(t, m.View(), "│ ")
}

func TestView_ContainsTimersHeader(t *testing.T) {
	m := NewDashboardModel().SetSize(100, 40)
	assert.Contains(t, m.View(), "Timers")
}

func TestView_ContainsVillageContent(t *testing.T) {
	m := NewDashboardModel().SetSize(100, 40)
	m = m.SetVillages([]*game.Village{{
		ID: 1, Name: "My Village", X: 123, Y: 456,
		Resources:  game.Resources{Wood: 5000, Stone: 3200, Iron: 1800},
		Population: 120, PopMax: 200,
		Units:      map[string]int{"Spear": 80},
		UnitsTotal: map[string]int{"Spear": 100},
	}})

	view := m.View()
	assert.Contains(t, view, "My Village")
	assert.Contains(t, view, "Wood: 5000")
	assert.Contains(t, view, "Spear: 80/100")
}

func TestView_ZeroWidthDoesNotPanic(t *testing.T) {
	m := NewDashboardModel()
	m = m.SetVillages([]*game.Village{{
		ID: 1, Name: "Alpha", X: 0, Y: 0,
		Resources: game.Resources{}, Units: map[string]int{}, UnitsTotal: map[string]int{},
	}})
	assert.NotPanics(t, func() { _ = m.View() })
}
```

- [ ] **Step 2: Run tests to confirm they fail**

```bash
go test ./internal/ui/views/... -run TestView -v
```

Expected: FAIL — old `View()` produces neither `│ ` divider nor separate timers panel.

- [ ] **Step 3: Rewrite View() and add renderLeft() in dashboard.go**

Replace the existing `View()` method and add `renderLeft()`:

```go
const timerPanelWidth = 32

func (m DashboardModel) View() string {
	if m.width == 0 {
		return infoStyle.Render("  Loading...")
	}

	leftWidth := m.width - timerPanelWidth - 2 // 2 for "│ "
	if leftWidth < 10 {
		leftWidth = 10
	}

	leftBlock := lipgloss.NewStyle().Width(leftWidth).Render(m.renderLeft(leftWidth))
	rightBlock := lipgloss.NewStyle().Width(timerPanelWidth).Render(m.renderTimersPanel())

	height := max(lipgloss.Height(leftBlock), lipgloss.Height(rightBlock))
	divLines := make([]string, height)
	for i := range divLines {
		divLines[i] = "│ "
	}

	return lipgloss.JoinHorizontal(lipgloss.Top, leftBlock, strings.Join(divLines, "\n"), rightBlock)
}

func (m DashboardModel) renderLeft(leftWidth int) string {
	var sb strings.Builder
	sb.WriteString(headerStyle.Render("Tribal Wars Bot") + "\n\n")

	if len(m.villages) == 0 {
		sb.WriteString(infoStyle.Render("  Discovering villages..."))
		return sb.String()
	}

	// cardContentWidth is the content area passed to lipgloss Width().
	// Total rendered card width = cardContentWidth + 4 (border 1 each side + padding 1 each side).
	// We leave 2 chars of margin on the left ("  " prefix) and let lipgloss fill the rest.
	cardContentWidth := leftWidth - 6 // 2 margin + 2 border + 2 padding
	if cardContentWidth < 4 {
		cardContentWidth = 4
	}

	for _, v := range m.villages {
		content := m.villageCard(v, cardContentWidth)
		title := fmt.Sprintf(" %s (%d|%d) ", v.Name, v.X, v.Y)
		card := villageStyle.Width(cardContentWidth).Title(title).Render(content)
		sb.WriteString("  " + card + "\n")
	}

	return sb.String()
}
```

- [ ] **Step 4: Run all tests**

```bash
go test ./internal/ui/views/... -v
```

Expected: PASS for all tests.

- [ ] **Step 5: Build the full project**

```bash
go build ./...
```

Expected: no errors.

- [ ] **Step 6: Commit**

```bash
git add internal/ui/views/dashboard.go internal/ui/views/dashboard_test.go
git commit -m "feat(dashboard): split-pane layout — village cards left, timers right"
```

---

## Self-Review

**Spec coverage check:**

| Spec requirement | Task |
|---|---|
| Split-pane: left = `width - 34`, right = 32, divider `│ ` | Task 5 |
| Village card: `Name (X\|Y)` as border title | Task 5 (`renderLeft` with `.Title()`) |
| Village card: resources on one line | Task 2 |
| Village card: population line | Task 2 |
| Village card: troops sorted alpha, greedy packing, `home/total` | Task 3 |
| Village card: per-village last action line | Task 2 |
| Remove global "Last action" header | Task 2 Step 4 |
| Timers: grouped by village, bold header | Task 4 |
| Timers: sorted by resume time within group | Task 4 |
| Timers: H:MM:SS / M:SS / ready countdown | Task 4 |
| Timers: blank line between groups | Task 4 |
| `lastEvents` map keyed by `VillageID` | Task 1 |

**No gaps found.**

**Placeholder scan:** No TBDs, no "similar to Task N", all code blocks present.

**Type consistency:**
- `renderTroops(v *game.Village, innerWidth int) string` — introduced in Task 2 stub, used in Task 2 `villageCard`, fully implemented in Task 3. ✓
- `formatCountdown(d time.Duration) string` — introduced and tested in Task 4. ✓
- `renderTimersPanel() string` — introduced in Task 4, called in Task 5 `View()`. ✓
- `renderLeft(leftWidth int) string` — introduced in Task 5. ✓
- `lastEvents map[int64]*scheduler.Event` — introduced in Task 1, read in Task 2 `villageCard`. ✓
