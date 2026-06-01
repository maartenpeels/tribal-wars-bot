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

func TestSetLastEvent_DelayingWithEmptyVillageName_NoTimer(t *testing.T) {
	m := NewDashboardModel()
	m = m.SetLastEvent(scheduler.Event{
		Type:       scheduler.EventDelaying,
		VillageID:  10,
		ActionName: "Farm",
		ResumeAt:   time.Now().Add(time.Minute),
	})
	assert.Empty(t, m.timers)
}

func TestSetLastEvent_DelayingAlsoStoresLastEvent(t *testing.T) {
	m := NewDashboardModel()
	future := time.Now().Add(5 * time.Minute)

	m = m.SetLastEvent(scheduler.Event{
		Type:        scheduler.EventDelaying,
		VillageID:   10,
		VillageName: "Alpha",
		ActionName:  "Farm",
		ResumeAt:    future,
	})

	assert.NotNil(t, m.lastEvents[10])
	assert.Equal(t, "Farm", m.lastEvents[10].ActionName)
	assert.Contains(t, m.timers, "Alpha/Farm")
}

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
	// width=10: "Axe: 20/50"=10 fits; adding "  Spear: 80/100" needs 15 more chars — new line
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
	// Within Alpha group, Farm (earlier) should appear before Train (later)
	assert.Greater(t, strings.Index(panel, "Train"), strings.Index(panel, "Farm"))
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
	m := NewDashboardModel() // width=0
	m = m.SetVillages([]*game.Village{{
		ID: 1, Name: "Alpha", X: 0, Y: 0,
		Resources: game.Resources{}, Units: map[string]int{}, UnitsTotal: map[string]int{},
	}})
	assert.NotPanics(t, func() { _ = m.View() })
}
