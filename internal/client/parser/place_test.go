package parser_test

import (
	"os"
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractUnits_ReturnsHomeUnits(t *testing.T) {
	html, err := os.ReadFile("testdata/units.html")
	require.NoError(t, err)

	units, err := parser.ExtractUnits(string(html))
	require.NoError(t, err)

	assert.Equal(t, 11, units["spear"])
	assert.Equal(t, 10, units["sword"])
	assert.Equal(t, 1, units["knight"])
	axeCount, ok := units["axe"]
	assert.True(t, ok, "axe should be present in map even with zero count")
	assert.Equal(t, 0, axeCount)
}

func TestExtractUnits_EmptyOnUnrelatedPage(t *testing.T) {
	html, err := os.ReadFile("testdata/village.html")
	require.NoError(t, err)

	units, err := parser.ExtractUnits(string(html))
	require.NoError(t, err)
	assert.Empty(t, units)
}
