package parser

import (
	"regexp"
	"strconv"
)

// reUitDitDorpRow matches the "From this village" row in the units table.
// "Uit dit dorp" is Dutch — this regex only works on Dutch-locale servers.
var reUitDitDorpRow = regexp.MustCompile(`(?s)>Uit dit dorp<.*?</tr>`)
var reUnitCount = regexp.MustCompile(`data-unit-count="(\d+)" class='unit-item unit-item-([^'\s]+)`)

// ExtractUnits parses own troops at home from the screen=place&mode=units HTML.
// Returns a map of unit name → quantity at home. Returns empty map (not an error)
// when the page does not contain the units table.
func ExtractUnits(html string) (map[string]int, error) {
	row := reUitDitDorpRow.FindString(html)
	if row == "" {
		return map[string]int{}, nil
	}
	matches := reUnitCount.FindAllStringSubmatch(row, -1)
	out := make(map[string]int, len(matches))
	for _, m := range matches {
		count, _ := strconv.Atoi(m[1])
		out[m[2]] = count
	}
	return out, nil
}
