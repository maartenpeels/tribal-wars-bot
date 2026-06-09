package parser_test

import (
	"os"
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractUnits(t *testing.T) {
	tests := []struct {
		file        string
		homeSpear   int
		homeSword   int
		homeKnight  int
		totalSpear  int
		totalSword  int
		totalKnight int
	}{
		{
			file:        "testdata/units.html",
			homeSpear:   0,
			homeSword:   10,
			homeKnight:  1,
			totalSpear:  20,
			totalSword:  10,
			totalKnight: 1,
		},
		{
			file:        "testdata/units_premium.html",
			homeSpear:   16,
			homeSword:   32,
			homeKnight:  1,
			totalSpear:  76,
			totalSword:  32,
			totalKnight: 1,
		},
		{
			file:       "testdata/units_classic.html",
			homeSpear:  44,
			homeSword:  40,
			totalSpear: 104,
			totalSword: 40,
		},
	}

	for _, tc := range tests {
		t.Run(tc.file, func(t *testing.T) {
			html, err := os.ReadFile(tc.file)
			require.NoError(t, err)

			home, total, err := parser.ExtractUnits(string(html))
			require.NoError(t, err)

			assert.Equal(t, tc.homeSpear, home["spear"], "spear: all away attacking")
			assert.Equal(t, tc.homeSword, home["sword"])
			assert.Equal(t, tc.homeKnight, home["knight"])
			_, ok := home["axe"]
			assert.True(t, ok, "axe should be present even with zero count")

			assert.Equal(t, tc.totalSpear, total["spear"])
			assert.Equal(t, tc.totalSword, total["sword"])
			assert.Equal(t, tc.totalKnight, total["knight"])
		})
	}
}

func TestExtractTrainUnitHomeAndTotal(t *testing.T) {
	tests := []struct {
		file      string
		homeSpear int
		homeSword int
		homeAxe   int
		totalSpear int
		totalSword int
		totalAxe  int
	}{
		{
			file:       "testdata/train.html",
			homeSpear:  1,
			totalSpear: 1,
		},
		{
			file:       "testdata/train_premium.html",
			homeSpear:  16,
			homeSword:  32,
			homeAxe:    6,
			totalSpear: 76,
			totalSword: 32,
			totalAxe:   6,
		},
		{
			file:       "testdata/train_classic.html",
			homeSpear:  44,
			homeSword:  40,
			homeAxe:    10,
			totalSpear: 104,
			totalSword: 40,
			totalAxe:   100,
		},
	}

	for _, tc := range tests {
		t.Run(tc.file, func(t *testing.T) {
			html, err := os.ReadFile(tc.file)
			require.NoError(t, err)

			home, total := parser.ExtractTrainUnitHomeAndTotal(string(html))

			assert.Equal(t, tc.homeSpear, home["spear"])
			assert.Equal(t, tc.homeSword, home["sword"])
			assert.Equal(t, tc.homeAxe, home["axe"])
			assert.Equal(t, tc.totalSpear, total["spear"])
			assert.Equal(t, tc.totalSword, total["sword"])
			assert.Equal(t, tc.totalAxe, total["axe"])
		})
	}
}

func TestExtractTrainCapacity(t *testing.T) {
	tests := []struct {
		file  string
		spear int
		sword int
		axe   int
	}{
		{file: "testdata/train.html", spear: 3},
		{file: "testdata/train_premium.html", spear: 1, sword: 0, axe: 0},
		{file: "testdata/train_classic.html", spear: 3, sword: 6, axe: 3},
	}

	for _, tc := range tests {
		t.Run(tc.file, func(t *testing.T) {
			html, err := os.ReadFile(tc.file)
			require.NoError(t, err)

			cap := parser.ExtractTrainCapacity(string(html))

			assert.Equal(t, tc.spear, cap["spear"])
			assert.Equal(t, tc.sword, cap["sword"])
			assert.Equal(t, tc.axe, cap["axe"])
		})
	}
}

func TestExtractTrainQueue(t *testing.T) {
	tests := []struct {
		file  string
		spear int
		sword int
		axe   int
	}{
		{file: "testdata/train.html"},
		{file: "testdata/train_premium.html", axe: 7},
		{file: "testdata/train_classic.html", spear: 3, sword: 25},
	}

	for _, tc := range tests {
		t.Run(tc.file, func(t *testing.T) {
			html, err := os.ReadFile(tc.file)
			require.NoError(t, err)

			q := parser.ExtractTrainQueue(string(html))

			assert.Equal(t, tc.spear, q["spear"])
			assert.Equal(t, tc.sword, q["sword"])
			assert.Equal(t, tc.axe, q["axe"])
		})
	}
}

func TestExtractUnits_EmptyOnUnrelatedPage(t *testing.T) {
	for _, file := range []string{"testdata/village.html", "testdata/village_premium.html"} {
		t.Run(file, func(t *testing.T) {
			html, err := os.ReadFile(file)
			require.NoError(t, err)

			home, total, err := parser.ExtractUnits(string(html))
			require.NoError(t, err)
			assert.Nil(t, home)
			assert.Nil(t, total)
		})
	}
}
