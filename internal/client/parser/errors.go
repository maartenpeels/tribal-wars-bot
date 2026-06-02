package parser

import (
	"regexp"
	"strings"
)

var (
	reJSONFailure  = regexp.MustCompile(`"success"\s*:\s*(?:0|false)`)
	reJSONErrorMsg = regexp.MustCompile(`"error"\s*:\s*"([^"]+)"`)
)

// ExtractServerError detects common Tribal Wars error indicators in a response body.
// Returns a non-empty string describing the error, or empty string when no error is detected.
func ExtractServerError(resp string) string {
	// HTML error box
	if strings.Contains(resp, `class="error_box"`) || strings.Contains(resp, `class='error_box'`) {
		return "server returned error"
	}
	// JSON AJAX response: {"success":0, ...} or {"success":false, ...}
	if reJSONFailure.MatchString(resp) {
		if m := reJSONErrorMsg.FindStringSubmatch(resp); m != nil {
			return m[1]
		}
		return "server rejected request"
	}
	return ""
}
