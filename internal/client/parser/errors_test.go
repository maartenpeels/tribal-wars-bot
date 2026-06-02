package parser_test

import (
	"testing"

	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/stretchr/testify/assert"
)

func TestExtractServerError_NoError(t *testing.T) {
	assert.Equal(t, "", parser.ExtractServerError("<html>all good</html>"))
	assert.Equal(t, "", parser.ExtractServerError(`{"success":1,"data":{}}`))
	assert.Equal(t, "", parser.ExtractServerError(`{"success": true}`))
	assert.Equal(t, "", parser.ExtractServerError(""))
}

func TestExtractServerError_HTMLErrorBox(t *testing.T) {
	html := `<div class="error_box">Not enough resources</div>`
	assert.Equal(t, "server returned error", parser.ExtractServerError(html))
}

func TestExtractServerError_HTMLErrorBoxSingleQuote(t *testing.T) {
	html := `<td class='error_box'>Invalid command</td>`
	assert.Equal(t, "server returned error", parser.ExtractServerError(html))
}

func TestExtractServerError_JSONSuccessZero(t *testing.T) {
	assert.Equal(t, "server rejected request", parser.ExtractServerError(`{"success":0}`))
	assert.Equal(t, "server rejected request", parser.ExtractServerError(`{"success": 0}`))
	assert.Equal(t, "server rejected request", parser.ExtractServerError(`{"success":false}`))
}

func TestExtractServerError_JSONSuccessZeroWithMessage(t *testing.T) {
	resp := `{"success":0,"error":"Not enough population"}`
	assert.Equal(t, "Not enough population", parser.ExtractServerError(resp))
}
