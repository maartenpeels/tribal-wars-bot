package views

import (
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
