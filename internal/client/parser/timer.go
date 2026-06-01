package parser

import (
	"regexp"
	"strconv"
	"time"
)

var reEndtime = regexp.MustCompile(`data-endtime="(\d+)"`)

// ExtractNextTimer scans the page for data-endtime attributes and returns the
// duration until the earliest future timer. Returns 0 if no active timer is found.
func ExtractNextTimer(html string) time.Duration {
	var earliest time.Duration
	for _, m := range reEndtime.FindAllStringSubmatch(html, -1) {
		ts, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			continue
		}
		d := time.Until(time.Unix(ts, 0))
		if d <= 0 {
			continue
		}
		if earliest == 0 || d < earliest {
			earliest = d
		}
	}
	return earliest
}
