package parser

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
)

// ErrSessionExpired is returned when the server responds with a login page,
// indicating the stored cookie is expired or invalid.
var ErrSessionExpired = errors.New("session expired")

var reVillageCoord = regexp.MustCompile(`\((\d+)\|(\d+)\)`)

// ParseVillageOverview extracts all player villages from the overview_villages page.
func ParseVillageOverview(html string) ([]game.Village, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, fmt.Errorf("overview: parse html: %w", err)
	}

	if doc.Find("input[name='password']").Length() > 0 {
		return nil, fmt.Errorf("overview: %w", ErrSessionExpired)
	}

	var villages []game.Village

	doc.Find("span.quickedit-vn[data-id]").Each(func(_ int, s *goquery.Selection) {
		idStr, _ := s.Attr("data-id")
		id, err := strconv.ParseInt(strings.TrimSpace(idStr), 10, 64)
		if err != nil {
			return
		}

		labelText := strings.TrimSpace(s.Find(".quickedit-label").Text())
		name := labelText
		v := game.Village{ID: id}

		if m := reVillageCoord.FindStringSubmatch(labelText); len(m) == 3 {
			v.X, _ = strconv.Atoi(m[1])
			v.Y, _ = strconv.Atoi(m[2])
			// Strip coordinates from name.
			name = strings.TrimSpace(reVillageCoord.Split(labelText, 2)[0])
		}
		v.Name = name

		villages = append(villages, v)
	})

	if len(villages) == 0 {
		return nil, fmt.Errorf("overview: no villages found — selector may need updating for this world's HTML")
	}
	return villages, nil
}
