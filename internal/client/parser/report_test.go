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

func TestParseReportList(t *testing.T) {
	html := `<html><body>
		<a href="/game.php?village=3456&amp;screen=report&amp;view=100">Report 1</a>
		<a href="/game.php?village=3456&amp;screen=report&amp;view=200">Report 2</a>
		<a href="/game.php?village=3456&amp;screen=report&amp;mode=attack&amp;action=del_one&amp;id=100&amp;h=abc">Delete</a>
		<a href="/game.php?village=3456&amp;screen=report&amp;view=100">Duplicate</a>
	</body></html>`

	ids := parser.ParseReportList(html)
	assert.Equal(t, []int64{100, 200}, ids, "should deduplicate and exclude delete links")
}

func TestParseReportList_Empty(t *testing.T) {
	ids := parser.ParseReportList("<html><body>no reports</body></html>")
	assert.Empty(t, ids)
}
