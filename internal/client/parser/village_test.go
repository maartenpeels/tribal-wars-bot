package parser_test

import (
	"os"
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseVillage(t *testing.T) {
	for _, file := range []string{"testdata/village.html", "testdata/village_premium.html"} {
		t.Run(file, func(t *testing.T) {
			html, err := os.ReadFile(file)
			require.NoError(t, err)

			v, err := parser.ParseVillage(string(html))
			require.NoError(t, err)

			assert.Greater(t, v.ID, int64(0))
			assert.NotEmpty(t, v.Name)
			assert.Greater(t, v.Storage, 0)
			assert.NotEmpty(t, v.Buildings)
		})
	}
}
