package parser

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/maartenpeels/tribal-wars-bot/internal/game"
)

// ParseWorldConfig parses the two world config XML responses into a WorldConfig.
func ParseWorldConfig(configXML, unitXML string) (*game.WorldConfig, error) {
	var cfg struct {
		XMLName   xml.Name `xml:"config"`
		Speed     string   `xml:"speed"`
		UnitSpeed string   `xml:"unit_speed"`
		Game      struct {
			Archer string `xml:"archer"`
			Church string `xml:"church"`
		} `xml:"game"`
	}
	if err := xml.Unmarshal([]byte(configXML), &cfg); err != nil {
		return nil, fmt.Errorf("world config xml: %w", err)
	}

	units, err := parseUnitInfo(unitXML)
	if err != nil {
		return nil, err
	}

	wc := &game.WorldConfig{
		HasArchers: cfg.Game.Archer == "1",
		HasChurch:  cfg.Game.Church == "1",
		Units:      units,
		Buildings:  make(map[string]game.BuildingCost),
	}
	fmt.Sscanf(cfg.Speed, "%f", &wc.Speed)
	fmt.Sscanf(cfg.UnitSpeed, "%f", &wc.UnitSpeed)

	return wc, nil
}

// parseUnitInfo handles the dynamic XML structure where each unit is its own element name.
func parseUnitInfo(xmlStr string) (map[string]game.UnitInfo, error) {
	type unitFields struct {
		BuildTime float64 `xml:"build_time"`
		Pop       int     `xml:"pop"`
		Speed     float64 `xml:"speed"`
		Attack    int     `xml:"attack"`
		DefInf    int     `xml:"defense"`
		DefCav    int     `xml:"defense_cavalry"`
		DefArch   int     `xml:"defense_archer"`
		Carry     int     `xml:"carry"`
	}

	dec := xml.NewDecoder(strings.NewReader(xmlStr))
	units := make(map[string]game.UnitInfo)
	depth := 0

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("unit info xml: %w", err)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth == 2 {
				var f unitFields
				if err := dec.DecodeElement(&f, &t); err != nil {
					return nil, fmt.Errorf("unit info xml: decode %s: %w", t.Name.Local, err)
				}
				depth-- // DecodeElement consumed the closing tag
				units[t.Name.Local] = game.UnitInfo{
					Name:      t.Name.Local,
					BuildTime: f.BuildTime,
					Pop:       f.Pop,
					Speed:     f.Speed,
					Attack:    f.Attack,
					DefInf:    f.DefInf,
					DefCav:    f.DefCav,
					DefArch:   f.DefArch,
					Carry:     f.Carry,
				}
			}
		case xml.EndElement:
			depth--
		}
	}

	if len(units) == 0 {
		return nil, fmt.Errorf("unit info xml: no units found")
	}
	return units, nil
}
