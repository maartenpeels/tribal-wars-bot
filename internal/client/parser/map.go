package parser

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"
)

// MapVillage is a single entry from /map/village.txt.
type MapVillage struct {
	ID       int64
	Name     string
	X        int
	Y        int
	PlayerID int64 // 0 = barbarian
	Points   int
}

// ParseMapVillages parses the comma-separated /map/village.txt response.
// Format per line: id,name,x,y,player_id,points,rank
func ParseMapVillages(body string) ([]MapVillage, error) {
	var villages []MapVillage
	scanner := bufio.NewScanner(strings.NewReader(body))
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		if line == "" {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 6 {
			continue
		}
		id, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			continue
		}
		x, _ := strconv.Atoi(parts[2])
		y, _ := strconv.Atoi(parts[3])
		playerID, _ := strconv.ParseInt(parts[4], 10, 64)
		points, _ := strconv.Atoi(parts[5])
		name := decodeTWString(parts[1])

		villages = append(villages, MapVillage{
			ID:       id,
			Name:     name,
			X:        x,
			Y:        y,
			PlayerID: playerID,
			Points:   points,
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("map parser: %w", err)
	}
	return villages, nil
}

// decodeTWString URL-decodes a Tribal Wars village name (+→space, %XX→char).
func decodeTWString(s string) string {
	s = strings.ReplaceAll(s, "+", " ")
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				b.WriteByte(byte(v))
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
