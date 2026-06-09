package parser

import (
	"regexp"
	"strconv"
)

// reUitDitDorpRow matches the "From this village" row in the units table.
// "Uit dit dorp" is Dutch — this regex only works on Dutch-locale servers.
var reUitDitDorpRow = regexp.MustCompile(`(?s)>Uit dit dorp<.*?</tr>`)
var reTransitTable = regexp.MustCompile(`(?s)id="units_transit".*?</table>`)
var reUnitCount = regexp.MustCompile(`data-unit-count="(\d+)" class='unit-item unit-item-([^'\s]+)`)

// reFormInput matches hidden input fields: name before value in the same tag.
var reFormInput = regexp.MustCompile(`(?s)<input[^>]+name="([^"]+)"[^>]+value="([^"]*)"`)

// reTrainQueueEntry matches a queued training row by anchoring on the CSS class that
// encodes the unit type, then capturing the integer count that follows the sprite div.
var reTrainQueueEntry = regexp.MustCompile(`unit_sprite_smaller (\w+)"></div>\s+(\d+)`)

// ExtractFormFields returns all input name→value pairs from the HTML, suitable
// for re-submitting a form (e.g. the rally point pre-attack and confirmation pages).
func ExtractFormFields(html string) map[string]string {
	out := make(map[string]string)
	for _, m := range reFormInput.FindAllStringSubmatch(html, -1) {
		out[m[1]] = m[2]
	}
	return out
}

// reSetMax matches the affordability link on the train screen, e.g. set_max('spear')">(3)
var reSetMax = regexp.MustCompile(`set_max\('(\w+)'\)">\((\d+)\)`)

// reTrainUnitCount matches a unit row on the screen=train page by anchoring on the
// data-unit attribute (e.g. data-unit="spear") and then finding the N/N count cell
// in the same row. Group 1 = unit name, group 2 = home count, group 3 = total count.
var reTrainUnitCount = regexp.MustCompile(`(?s)data-unit="(\w+)".*?<td[^>]*text-align:\s*center[^>]*>(\d+)/(\d+)</td>`)

// ExtractTrainCapacity parses how many of each unit can be afforded right now
// from the screen=train page. Returns 0 for units not shown (unavailable/not researched).
func ExtractTrainCapacity(html string) map[string]int {
	out := make(map[string]int)
	for _, m := range reSetMax.FindAllStringSubmatch(html, -1) {
		n, _ := strconv.Atoi(m[2])
		out[m[1]] = n
	}
	return out
}

// ExtractTrainUnitCounts parses the "In het dorp/Totaal" column on the screen=train page.
// Returns the total count (home + away) per unit — the second number in "N/N".
func ExtractTrainUnitCounts(html string) map[string]int {
	out := make(map[string]int)
	for _, m := range reTrainUnitCount.FindAllStringSubmatch(html, -1) {
		total, _ := strconv.Atoi(m[3])
		out[m[1]] = total
	}
	return out
}

// ExtractTrainUnitHomeAndTotal parses both the home count and the total count
// (including units in training queue or away) from a building training page
// (screen=barracks, screen=stable, screen=garage).
func ExtractTrainUnitHomeAndTotal(html string) (home, total map[string]int) {
	home = make(map[string]int)
	total = make(map[string]int)
	for _, m := range reTrainUnitCount.FindAllStringSubmatch(html, -1) {
		h, _ := strconv.Atoi(m[2])
		t, _ := strconv.Atoi(m[3])
		home[m[1]] = h
		total[m[1]] = t
	}
	return home, total
}

// ExtractTrainQueue parses the training queue on a building training page
// (screen=barracks, screen=stable). Returns how many of each unit are currently
// queued (including the batch currently in training).
func ExtractTrainQueue(html string) map[string]int {
	out := make(map[string]int)
	for _, m := range reTrainQueueEntry.FindAllStringSubmatch(html, -1) {
		n, _ := strconv.Atoi(m[2])
		out[m[1]] += n
	}
	return out
}

// ExtractUnits parses own troops from screen=place&mode=units HTML.
// Returns home (units at home, available to send) and total (home + on-the-move).
// Both maps are empty (not an error) when the page has no units table.
func ExtractUnits(html string) (home, total map[string]int, err error) {
	homeRow := reUitDitDorpRow.FindString(html)
	if homeRow == "" {
		return nil, nil, nil
	}
	home = make(map[string]int)
	for _, m := range reUnitCount.FindAllStringSubmatch(homeRow, -1) {
		count, _ := strconv.Atoi(m[1])
		home[m[2]] = count
	}
	total = make(map[string]int, len(home))
	for k, v := range home {
		total[k] = v
	}
	if transit := reTransitTable.FindString(html); transit != "" {
		for _, m := range reUnitCount.FindAllStringSubmatch(transit, -1) {
			count, _ := strconv.Atoi(m[1])
			total[m[2]] += count
		}
	}
	return home, total, nil
}
