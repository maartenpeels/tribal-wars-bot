package parser_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractNextTimer_FutureTimestamp(t *testing.T) {
	future := time.Now().Add(5 * time.Minute).Unix()
	html := fmt.Sprintf(`<span class="timer" data-endtime="%d"></span>`, future)

	d := parser.ExtractNextTimer(html)

	assert.InDelta(t, (5 * time.Minute).Seconds(), d.Seconds(), 2)
}

func TestExtractNextTimer_PastTimestamp(t *testing.T) {
	past := time.Now().Add(-1 * time.Minute).Unix()
	html := fmt.Sprintf(`<span class="timer" data-endtime="%d"></span>`, past)

	d := parser.ExtractNextTimer(html)

	assert.Equal(t, time.Duration(0), d, "past timer should return 0")
}

func TestExtractNextTimer_NoTimer(t *testing.T) {
	assert.Equal(t, time.Duration(0), parser.ExtractNextTimer("<html>no timers here</html>"))
}

func TestExtractNextTimer_EarliestOfMultiple(t *testing.T) {
	soon := time.Now().Add(2 * time.Minute).Unix()
	later := time.Now().Add(10 * time.Minute).Unix()
	html := fmt.Sprintf(
		`<span data-endtime="%d"></span><span data-endtime="%d"></span>`,
		later, soon,
	)

	d := parser.ExtractNextTimer(html)

	assert.InDelta(t, (2 * time.Minute).Seconds(), d.Seconds(), 2)
}

func TestExtractNextTimer_MainBuildPage(t *testing.T) {
	tests := []struct {
		file         string
		wantHasTimer bool
	}{
		{file: "testdata/main_build_in_progress.html", wantHasTimer: true},
		{file: "testdata/main_premium.html", wantHasTimer: false},
	}

	for _, tc := range tests {
		t.Run(tc.file, func(t *testing.T) {
			html, err := os.ReadFile(tc.file)
			require.NoError(t, err)

			assert.Equal(t, tc.wantHasTimer, strings.Contains(string(html), "data-endtime="))
		})
	}
}

func TestExtractBuildings_MainScreen(t *testing.T) {
	tests := []struct {
		file    string
		main    int
		farm    int
		storage int
	}{
		{file: "testdata/main_build_in_progress.html", main: 3, farm: 1, storage: 1},
		{file: "testdata/main_premium.html", main: 9, farm: 5, storage: 5},
	}

	for _, tc := range tests {
		t.Run(tc.file, func(t *testing.T) {
			html, err := os.ReadFile(tc.file)
			require.NoError(t, err)

			buildings, err := parser.ExtractBuildings(string(html))
			require.NoError(t, err)

			assert.Equal(t, tc.main, buildings["main"], "main level")
			assert.Equal(t, tc.farm, buildings["farm"])
			assert.Equal(t, tc.storage, buildings["storage"])
		})
	}
}
