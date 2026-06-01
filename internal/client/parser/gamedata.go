package parser

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var reGameData = regexp.MustCompile(`TribalWars\.updateGameData\((.+?)\);`)

// RawGameData is the parsed structure of TribalWars.updateGameData().
type RawGameData struct {
	Village struct {
		ID        int64             `json:"id"`
		Name      string            `json:"name"`
		X         int               `json:"x"`
		Y         int               `json:"y"`
		Wood      int               `json:"wood"`
		Stone     int               `json:"stone"`
		Iron      int               `json:"iron"`
		Storage   int               `json:"storage_max"`
		Pop       int               `json:"pop"`
		PopMax    int               `json:"pop_max"`
		Buildings map[string]string `json:"buildings"`
	} `json:"village"`
}

// BuildingInfo holds the cost and prerequisite status for upgrading one building level.
type BuildingInfo struct {
	Wood     int
	Stone    int
	Iron     int
	Pop      int
	CanBuild bool
}

// ExtractGameData parses the TribalWars.updateGameData() call from page HTML.
func ExtractGameData(html string) (*RawGameData, error) {
	m := reGameData.FindStringSubmatch(html)
	if len(m) < 2 {
		return nil, fmt.Errorf("gamedata: TribalWars.updateGameData not found in page")
	}
	var data RawGameData
	if err := json.Unmarshal([]byte(m[1]), &data); err != nil {
		return nil, fmt.Errorf("gamedata: unmarshal: %w", err)
	}
	return &data, nil
}

// ExtractBuildings parses building levels from the updateGameData JSON.
// Returns a map of building name → current level.
func ExtractBuildings(html string) (map[string]int, error) {
	data, err := ExtractGameData(html)
	if err != nil {
		return nil, fmt.Errorf("buildings: %w", err)
	}
	if data.Village.Buildings == nil {
		return nil, fmt.Errorf("buildings: no buildings found in game data")
	}
	out := make(map[string]int, len(data.Village.Buildings))
	for name, levelStr := range data.Village.Buildings {
		level, _ := strconv.Atoi(levelStr)
		out[name] = level
	}
	return out, nil
}

// ExtractBuildingCosts parses BuildingMain.buildings from the main screen HTML.
// Returns cost and prerequisite info for each building at its next level.
func ExtractBuildingCosts(html string) (map[string]BuildingInfo, error) {
	jsonStr := extractJSONObject(html, "BuildingMain.buildings = ")
	if jsonStr == "" {
		return nil, fmt.Errorf("building costs: BuildingMain.buildings not found")
	}

	var raw map[string]struct {
		Wood     int  `json:"wood"`
		Stone    int  `json:"stone"`
		Iron     int  `json:"iron"`
		Pop      int  `json:"pop"`
		CanBuild bool `json:"can_build"`
	}
	if err := json.Unmarshal([]byte(jsonStr), &raw); err != nil {
		return nil, fmt.Errorf("building costs: unmarshal: %w", err)
	}

	out := make(map[string]BuildingInfo, len(raw))
	for name, b := range raw {
		out[name] = BuildingInfo{
			Wood:     b.Wood,
			Stone:    b.Stone,
			Iron:     b.Iron,
			Pop:      b.Pop,
			CanBuild: b.CanBuild,
		}
	}
	return out, nil
}

// extractJSONObject finds the JSON object starting after prefix using brace matching.
func extractJSONObject(s, prefix string) string {
	idx := strings.Index(s, prefix)
	if idx < 0 {
		return ""
	}
	s = s[idx+len(prefix):]
	start := strings.Index(s, "{")
	if start < 0 {
		return ""
	}
	depth := 0
	for i := start; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}
	return ""
}
