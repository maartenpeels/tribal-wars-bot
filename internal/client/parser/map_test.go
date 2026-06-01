package parser_test

import (
	"os"
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseMapVillages_ParsedCorrectly(t *testing.T) {
	body, err := os.ReadFile("testdata/map_village.txt")
	require.NoError(t, err)

	villages, err := parser.ParseMapVillages(string(body))
	require.NoError(t, err)
	require.NotEmpty(t, villages)

	first := villages[0]
	assert.Equal(t, int64(1), first.ID)
	assert.Equal(t, "chantika's dorp", first.Name)
	assert.Equal(t, 492, first.X)
	assert.Equal(t, 444, first.Y)
	assert.Equal(t, int64(487856368), first.PlayerID)
	assert.Equal(t, 5063, first.Points)
}

func TestParseMapVillages_BarbarianHasZeroPlayerID(t *testing.T) {
	body, err := os.ReadFile("testdata/map_village.txt")
	require.NoError(t, err)

	villages, err := parser.ParseMapVillages(string(body))
	require.NoError(t, err)

	var found bool
	for _, v := range villages {
		if v.PlayerID == 0 {
			found = true
			break
		}
	}
	assert.True(t, found, "expected at least one barbarian village (playerID=0)")
}
