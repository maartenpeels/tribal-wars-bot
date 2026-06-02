package parser

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var reSmithTechs = regexp.MustCompile(`(?s)BuildingSmith\.techs = (\{.+?\});`)

// SmithUnit holds the research state for a single unit type at the smith.
type SmithUnit struct {
	Level        int
	CanResearch  bool
	ResearchTime time.Duration
}

type rawSmithUnit struct {
	Level        string `json:"level"`
	CanResearch  bool   `json:"can_research"`
	ResearchTime string `json:"research_time"`
}

type rawSmithData struct {
	Available map[string]rawSmithUnit `json:"available"`
}

// ParseSmithData extracts per-unit research state from the smith screen HTML.
// Returns nil if the BuildingSmith.techs block is absent (smith not built yet).
func ParseSmithData(html string) map[string]SmithUnit {
	m := reSmithTechs.FindStringSubmatch(html)
	if len(m) < 2 {
		return nil
	}
	var raw rawSmithData
	if err := json.Unmarshal([]byte(m[1]), &raw); err != nil {
		return nil
	}
	out := make(map[string]SmithUnit, len(raw.Available))
	for unit, u := range raw.Available {
		level, _ := strconv.Atoi(u.Level)
		out[unit] = SmithUnit{
			Level:        level,
			CanResearch:  u.CanResearch,
			ResearchTime: parseResearchTime(u.ResearchTime),
		}
	}
	return out
}

// parseResearchTime converts "H:MM:SS" to a time.Duration.
func parseResearchTime(s string) time.Duration {
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return 0
	}
	h, _ := strconv.Atoi(parts[0])
	m, _ := strconv.Atoi(parts[1])
	sec, _ := strconv.Atoi(parts[2])
	return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(sec)*time.Second
}
