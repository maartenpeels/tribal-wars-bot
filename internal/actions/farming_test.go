package actions_test

import (
	"context"
	"testing"
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/actions"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeFarmTemplateSource struct {
	templates []map[string]int
}

func (f *fakeFarmTemplateSource) ActiveFarmTemplates(village *game.Village) []map[string]int {
	return f.templates
}

// Compile-time proof that TroopsAction satisfies FarmTemplateSource.
var _ actions.FarmTemplateSource = (*actions.TroopsAction)(nil)

func TestFarmAction_NoTemplates_ReturnsEarlyWithMessage(t *testing.T) {
	action := actions.NewFarmAction(nil, nil, nil, &fakeFarmTemplateSource{}, 10, time.Minute, 5, 500, 100, 0.5, 2.0, time.Second, 5*time.Second)

	village := &game.Village{
		ID:        1,
		Buildings: map[string]int{"barracks": 1},
		Units:     map[string]int{"spear": 100},
	}

	result, err := action.Run(context.Background(), village)
	require.NoError(t, err)
	assert.True(t, result.Success)
	assert.Equal(t, "no farm templates for current stage", result.Message)
}

func TestSortByNextAvailable_HighYieldFirst(t *testing.T) {
	now := time.Now()
	cooldown := 60 * time.Minute

	// high-yield target attacked 40min ago → nextAvail = 40min ago + (60min * 0.5) = 10min ago (overdue)
	high := storage.FarmTarget{GameID: 1, LastAttacked: now.Add(-40 * time.Minute)}
	highReports := []storage.FarmReport{
		{LootWood: 300, LootClay: 300, LootIron: 300}, // avg=900 > 500 = high tier
	}

	// low-yield target attacked 10min ago → nextAvail = 10min ago + (60min * 2.0) = 50min from now (not ready)
	low := storage.FarmTarget{GameID: 2, LastAttacked: now.Add(-10 * time.Minute)}
	lowReports := []storage.FarmReport{
		{LootWood: 10, LootClay: 10, LootIron: 10}, // avg=30 < 100 = low tier
	}

	ranked := actions.RankTargets(
		[]storage.FarmTarget{low, high},
		map[int64][]storage.FarmReport{1: highReports, 2: lowReports},
		cooldown, 500, 100, 0.5, 2.0,
	)

	require.Len(t, ranked, 2)
	assert.Equal(t, int64(1), ranked[0].GameID, "high-yield overdue target should be first")
	assert.Equal(t, int64(2), ranked[1].GameID, "low-yield not-ready target should be last")
}
