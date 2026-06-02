package engine

import (
	"fmt"

	httpclient "github.com/maartenpeels/tribal-wars-bot/internal/client/http"
	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage/repositories"
)

// Discoverer fetches and syncs all player villages to the database.
type Discoverer struct {
	client   *httpclient.Client
	villages *repositories.VillageRepository
}

func NewDiscoverer(client *httpclient.Client, villages *repositories.VillageRepository) *Discoverer {
	return &Discoverer{client: client, villages: villages}
}

// Sync fetches the village overview page, parses all villages,
// fetches each village detail, and upserts them all into the DB.
func (d *Discoverer) Sync() ([]*game.Village, error) {
	body, err := d.client.Get("/game.php?screen=overview_villages&mode=prod")
	if err != nil {
		return nil, fmt.Errorf("discovery: fetch overview: %w", err)
	}

	overview, err := parser.ParseVillageOverview(body)
	if err != nil {
		return nil, fmt.Errorf("discovery: parse overview: %w", err)
	}

	var result []*game.Village
	for _, ov := range overview {
		detail, err := d.fetchDetail(ov.ID)
		if err != nil {
			detail = &ov
		}
		// The village overview page has no troop table; merge stored unit counts so
		// the UI shows troops that were populated by actions (e.g. farming).
		if detail.Units == nil {
			if stored, err := d.villages.GetByGameID(detail.ID); err == nil && len(stored.Units) > 0 {
				detail.Units = stored.Units
				detail.UnitsTotal = stored.UnitsTotal
			}
		}
		if err := d.upsert(detail); err != nil {
			return nil, fmt.Errorf("discovery: upsert village %d: %w", detail.ID, err)
		}
		result = append(result, detail)
	}
	return result, nil
}

func (d *Discoverer) fetchDetail(villageID int64) (*game.Village, error) {
	body, err := d.client.Get(fmt.Sprintf("/game.php?village=%d&screen=overview", villageID))
	if err != nil {
		return nil, err
	}
	return parser.ParseVillage(body)
}

func (d *Discoverer) upsert(v *game.Village) error {
	return d.villages.UpsertFromGame(v)
}
