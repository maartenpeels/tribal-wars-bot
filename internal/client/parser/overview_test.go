package parser_test

import (
	"errors"
	"os"
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseVillageOverview(t *testing.T) {
	for _, file := range []string{"testdata/overview.html", "testdata/overview_premium.html"} {
		t.Run(file, func(t *testing.T) {
			html, err := os.ReadFile(file)
			require.NoError(t, err)

			villages, err := parser.ParseVillageOverview(string(html))
			require.NoError(t, err)

			require.NotEmpty(t, villages, "should find at least one village")
			assert.Greater(t, villages[0].ID, int64(0))
			assert.NotEmpty(t, villages[0].Name)
		})
	}
}

func TestParseVillageOverview_LoginPage(t *testing.T) {
	html, err := os.ReadFile("testdata/login.html")
	require.NoError(t, err)

	_, err = parser.ParseVillageOverview(string(html))
	require.Error(t, err)
	assert.True(t, errors.Is(err, parser.ErrSessionExpired), "expected ErrSessionExpired, got: %v", err)
}
