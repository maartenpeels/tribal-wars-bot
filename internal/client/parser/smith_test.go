package parser_test

import (
	"os"
	"testing"
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseSmithData(t *testing.T) {
	tests := []struct {
		file            string
		axeLevel        int
		axeCanResearch  bool
		axeResearchTime time.Duration
	}{
		{
			file:            "testdata/smith.html",
			axeLevel:        0,
			axeCanResearch:  true,
			axeResearchTime: 43*time.Minute + 23*time.Second,
		},
		{
			file:           "testdata/smith_premium.html",
			axeLevel:       1,
			axeCanResearch: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.file, func(t *testing.T) {
			html, err := os.ReadFile(tc.file)
			require.NoError(t, err)

			units := parser.ParseSmithData(string(html))
			require.NotNil(t, units, "ParseSmithData should return a non-nil map for the real fixture")

			t.Run("spear is researched (level 1, cannot research again)", func(t *testing.T) {
				spear, ok := units["spear"]
				require.True(t, ok, "spear should be present in the map")
				assert.Equal(t, 1, spear.Level)
				assert.False(t, spear.CanResearch)
			})

			t.Run("axe", func(t *testing.T) {
				axe, ok := units["axe"]
				require.True(t, ok, "axe should be present in the map")
				assert.Equal(t, tc.axeLevel, axe.Level)
				assert.Equal(t, tc.axeCanResearch, axe.CanResearch)
				assert.Equal(t, tc.axeResearchTime, axe.ResearchTime)
			})

			t.Run("spy is blocked by missing building prereq", func(t *testing.T) {
				spy, ok := units["spy"]
				require.True(t, ok, "spy should be present in the map")
				assert.Equal(t, 0, spy.Level)
				assert.False(t, spy.CanResearch)
			})
		})
	}
}

func TestParseSmithData_NoBlock(t *testing.T) {
	result := parser.ParseSmithData("<html><body>no smith here</body></html>")
	assert.Nil(t, result, "ParseSmithData should return nil when BuildingSmith.techs block is absent")
}
