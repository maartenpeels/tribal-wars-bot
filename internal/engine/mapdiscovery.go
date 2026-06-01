package engine

import (
	"fmt"
	"log/slog"
	"math"
	"time"

	httpclient "github.com/maartenpeels/tribal-wars-bot/internal/client/http"
	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage/repositories"
)

// MapDiscoveryConfig controls which villages are eligible as farm targets.
type MapDiscoveryConfig struct {
	Radius     int
	MinPoints  int
	MaxPoints  int
}

// MapDiscoverer fetches the world map and upserts barbarian villages within
// range of any player village into the farm_targets table.
type MapDiscoverer struct {
	client   *httpclient.Client
	targets  *repositories.FarmTargetRepository
	cfg      MapDiscoveryConfig
}

func NewMapDiscoverer(client *httpclient.Client, targets *repositories.FarmTargetRepository, cfg MapDiscoveryConfig) *MapDiscoverer {
	return &MapDiscoverer{client: client, targets: targets, cfg: cfg}
}

// Sync fetches /map/village.txt, filters barbarian villages in range of each
// player village, and upserts them. Stale entries (not seen in 24h) are pruned.
func (d *MapDiscoverer) Sync(playerVillages []*game.Village) error {
	body, err := d.client.Get("/map/village.txt")
	if err != nil {
		return fmt.Errorf("map discovery: fetch: %w", err)
	}

	all, err := parser.ParseMapVillages(body)
	if err != nil {
		return fmt.Errorf("map discovery: parse: %w", err)
	}

	found := 0
	for _, v := range all {
		if v.PlayerID != 0 {
			continue
		}
		if v.Points < d.cfg.MinPoints || v.Points > d.cfg.MaxPoints {
			continue
		}
		if !d.inRangeOfAny(v.X, v.Y, playerVillages) {
			continue
		}
		if err := d.targets.Upsert(&storage.FarmTarget{
			GameID: v.ID,
			Name:   v.Name,
			X:      v.X,
			Y:      v.Y,
			Points: v.Points,
		}); err != nil {
			slog.Warn("map discovery: upsert failed", "id", v.ID, "err", err)
			continue
		}
		found++
	}

	if err := d.targets.DeleteStale(time.Now().Add(-24 * time.Hour)); err != nil {
		slog.Warn("map discovery: prune stale targets failed", "err", err)
	}

	slog.Info("map discovery: sync complete", "found", found, "total_map", len(all))
	return nil
}

func (d *MapDiscoverer) inRangeOfAny(x, y int, villages []*game.Village) bool {
	for _, v := range villages {
		dist := math.Sqrt(math.Pow(float64(v.X-x), 2) + math.Pow(float64(v.Y-y), 2))
		if dist <= float64(d.cfg.Radius) {
			return true
		}
	}
	return false
}
