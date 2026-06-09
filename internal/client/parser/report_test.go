package parser_test

import (
	"os"
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseReport(t *testing.T) {
	html, err := os.ReadFile("testdata/attack_report.html")
	require.NoError(t, err)

	detail, ok := parser.ParseReport(string(html))
	require.True(t, ok, "ParseReport should succeed")

	assert.Equal(t, int64(3796), detail.TargetGameID)
	assert.Equal(t, 30, detail.OwnSent)
	assert.Equal(t, 1, detail.OwnLost)
	assert.Equal(t, 11, detail.LootWood)
	assert.Equal(t, 11, detail.LootClay)
	assert.Equal(t, 11, detail.LootIron)
	assert.False(t, detail.HasDefenders)
}

func TestParseReport_MissingDefenderTable(t *testing.T) {
	_, ok := parser.ParseReport("<html><body>no report here</body></html>")
	assert.False(t, ok, "ParseReport should return false for non-report HTML")
}
