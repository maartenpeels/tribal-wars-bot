package parser

import (
	"fmt"

	"github.com/maartenpeels/tribal-wars-bot/internal/game"
)

// TryUpdateVillage extracts whatever state is available from any game page HTML
// and updates the village in place. Fields are only overwritten when successfully
// parsed, so partial pages (e.g. barracks screen) still refresh what they contain.
func TryUpdateVillage(html string, v *game.Village) {
	if data, err := ExtractGameData(html); err == nil {
		v.Resources = game.Resources{
			Wood:  data.Village.Wood,
			Stone: data.Village.Stone,
			Iron:  data.Village.Iron,
		}
		v.Storage    = data.Village.Storage
		v.Population = data.Village.Pop
		v.PopMax     = data.Village.PopMax
	}
	if buildings, err := ExtractBuildings(html); err == nil {
		v.Buildings = buildings
	}
	if home, total, err := ExtractUnits(html); err == nil && home != nil {
		v.Units = home
		v.UnitsTotal = total
	}
}

// ParseVillage extracts the full village state from a village overview page.
func ParseVillage(html string) (*game.Village, error) {
	data, err := ExtractGameData(html)
	if err != nil {
		return nil, fmt.Errorf("village: %w", err)
	}

	buildings, err := ExtractBuildings(html)
	if err != nil {
		return nil, fmt.Errorf("village: %w", err)
	}

	home, total, err := ExtractUnits(html)
	if err != nil {
		return nil, fmt.Errorf("village: %w", err)
	}

	return &game.Village{
		ID:   data.Village.ID,
		Name: data.Village.Name,
		X:    data.Village.X,
		Y:    data.Village.Y,
		Resources: game.Resources{
			Wood:  data.Village.Wood,
			Stone: data.Village.Stone,
			Iron:  data.Village.Iron,
		},
		Storage:    data.Village.Storage,
		Population: data.Village.Pop,
		PopMax:     data.Village.PopMax,
		Buildings:  buildings,
		Units:      home,
		UnitsTotal: total,
	}, nil
}
