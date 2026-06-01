package actions_test

import (
	"context"
	"testing"
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/actions"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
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
	action := actions.NewFarmAction(nil, nil, &fakeFarmTemplateSource{}, 10, time.Minute, time.Second, 5*time.Second)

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
