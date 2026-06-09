package parser

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// ReportDetail holds the parsed outcome of a single attack report.
type ReportDetail struct {
	TargetGameID int64
	LootWood     int
	LootClay     int
	LootIron     int
	OwnSent      int
	OwnLost      int
	HasDefenders bool
}

// ParseReport extracts attack outcome data from an individual report page.
// Returns (detail, true) on success, (zero, false) if the page is not a valid report.
func ParseReport(html string) (ReportDetail, bool) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return ReportDetail{}, false
	}

	defSel := doc.Find("#attack_info_def .village_anchor")
	if defSel.Length() == 0 {
		return ReportDetail{}, false
	}
	targetIDStr, _ := defSel.Attr("data-id")
	targetID, err := strconv.ParseInt(strings.TrimSpace(targetIDStr), 10, 64)
	if err != nil {
		return ReportDetail{}, false
	}

	sumUnitCounts := func(sel *goquery.Selection, rowIdx int) int {
		var total int
		sel.Find("tr").Eq(rowIdx).Find("[data-unit-count]").Each(func(_ int, s *goquery.Selection) {
			n, _ := strconv.Atoi(s.AttrOr("data-unit-count", "0"))
			total += n
		})
		return total
	}

	attUnits := doc.Find("#attack_info_att_units")
	ownSent := sumUnitCounts(attUnits, 1)
	ownLost := sumUnitCounts(attUnits, 2)

	defUnits := doc.Find("#attack_info_def_units")
	defCount := sumUnitCounts(defUnits, 1)
	defLost := sumUnitCounts(defUnits, 2)

	lootWood, lootClay, lootIron := parseLoot(doc)

	return ReportDetail{
		TargetGameID: targetID,
		LootWood:     lootWood,
		LootClay:     lootClay,
		LootIron:     lootIron,
		OwnSent:      ownSent,
		OwnLost:      ownLost,
		HasDefenders: defCount-defLost > 0,
	}, true
}

func parseLoot(doc *goquery.Document) (wood, clay, iron int) {
	nowraps := doc.Find("#attack_results .nowrap")
	if nowraps.Length() < 3 {
		return 0, 0, 0
	}
	parse := func(i int) int {
		n, _ := strconv.Atoi(strings.TrimSpace(nowraps.Eq(i).Text()))
		return n
	}
	return parse(0), parse(1), parse(2)
}

// reReportViewLink extracts report IDs from the attack report list page.
var reReportViewLink = regexp.MustCompile(`screen=report[^"]*(?:[?&]|&amp;)view=(\d+)`)

// ParseReportList extracts attack report IDs from the report list page
// (screen=report&mode=attack). Deduplicates IDs.
func ParseReportList(html string) []int64 {
	seen := make(map[int64]bool)
	var ids []int64
	for _, m := range reReportViewLink.FindAllStringSubmatch(html, -1) {
		id, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}
