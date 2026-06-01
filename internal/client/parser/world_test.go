package parser_test

import (
	"os"
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseWorldConfig(t *testing.T) {
	configXML, err := os.ReadFile("testdata/world_config.xml")
	require.NoError(t, err)
	unitXML, err := os.ReadFile("testdata/unit_info.xml")
	require.NoError(t, err)

	wc, err := parser.ParseWorldConfig(string(configXML), string(unitXML))
	require.NoError(t, err)

	assert.Greater(t, wc.Speed, 0.0)
	assert.Greater(t, wc.UnitSpeed, 0.0)
	assert.NotEmpty(t, wc.Units)
	_, hasAxe := wc.Units["axe"]
	assert.True(t, hasAxe, "axe unit must exist")
}
