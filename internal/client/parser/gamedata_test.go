package parser_test

import (
	"os"
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractGameData(t *testing.T) {
	for _, file := range []string{"testdata/village.html", "testdata/village_premium.html"} {
		t.Run(file, func(t *testing.T) {
			html, err := os.ReadFile(file)
			require.NoError(t, err)

			data, err := parser.ExtractGameData(string(html))
			require.NoError(t, err)

			assert.Greater(t, data.Village.ID, int64(0))
			assert.NotEmpty(t, data.Village.Name)
			assert.Greater(t, data.Village.Wood, 0)
		})
	}
}

func TestExtractBuildings(t *testing.T) {
	for _, file := range []string{"testdata/village.html", "testdata/village_premium.html"} {
		t.Run(file, func(t *testing.T) {
			html, err := os.ReadFile(file)
			require.NoError(t, err)

			buildings, err := parser.ExtractBuildings(string(html))
			require.NoError(t, err)

			assert.Greater(t, buildings["main"], 0, "main building should be at least level 1")
		})
	}
}

func TestExtractBuildingCosts(t *testing.T) {
	for _, file := range []string{"testdata/main_build_in_progress.html", "testdata/main_premium.html"} {
		t.Run(file, func(t *testing.T) {
			html, err := os.ReadFile(file)
			require.NoError(t, err)

			costs, err := parser.ExtractBuildingCosts(string(html))
			require.NoError(t, err)

			require.NotEmpty(t, costs)

			main, ok := costs["main"]
			require.True(t, ok, "main building should be present")
			assert.Greater(t, main.Wood, 0)
			assert.Greater(t, main.Stone, 0)
			assert.Greater(t, main.Iron, 0)
			assert.True(t, main.CanBuild, "main should be buildable (no prereqs)")

			barracks, ok := costs["barracks"]
			require.True(t, ok, "barracks should be present")
			assert.True(t, barracks.CanBuild, "barracks prereqs should be met at main level 3")
		})
	}
}
