package parser_test

import (
	"os"
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractUnits(t *testing.T) {
	html, err := os.ReadFile("testdata/units.html")
	require.NoError(t, err)

	home, total, err := parser.ExtractUnits(string(html))
	require.NoError(t, err)

	// Home: only troops currently in the village.
	assert.Equal(t, 0, home["spear"], "spear: all away attacking")
	assert.Equal(t, 10, home["sword"])
	assert.Equal(t, 1, home["knight"])
	_, ok := home["axe"]
	assert.True(t, ok, "axe should be present even with zero count")

	// Total: home + transit (20 spears are attacking).
	assert.Equal(t, 20, total["spear"])
	assert.Equal(t, 10, total["sword"])
	assert.Equal(t, 1, total["knight"])
}

func TestExtractUnits_EmptyOnUnrelatedPage(t *testing.T) {
	html, err := os.ReadFile("testdata/village.html")
	require.NoError(t, err)

	home, total, err := parser.ExtractUnits(string(html))
	require.NoError(t, err)
	assert.Nil(t, home)
	assert.Nil(t, total)
}
