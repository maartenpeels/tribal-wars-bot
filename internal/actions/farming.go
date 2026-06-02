package actions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	httpclient "github.com/maartenpeels/tribal-wars-bot/internal/client/http"
	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage/repositories"
)

// errTargetBlocked is returned when the server permanently rejects an attack on a target.
var errTargetBlocked = errors.New("target blocked by server")

// FarmTemplateSource provides the active farming unit maps for a village's current stage.
type FarmTemplateSource interface {
	ActiveFarmTemplates(village *game.Village) []map[string]int
}

// FarmAction sends farming attacks against barbarian villages stored in the DB.
// Attack unit compositions come from the active stage of a FarmTemplateSource.
type FarmAction struct {
	client     *httpclient.Client
	targets    *repositories.FarmTargetRepository
	troops     FarmTemplateSource
	maxTargets int
	cooldown   time.Duration
	min, max   time.Duration
}

func NewFarmAction(
	client *httpclient.Client,
	targets *repositories.FarmTargetRepository,
	troops FarmTemplateSource,
	maxTargets int,
	cooldown, min, max time.Duration,
) *FarmAction {
	return &FarmAction{
		client:     client,
		targets:    targets,
		troops:     troops,
		maxTargets: maxTargets,
		cooldown:   cooldown,
		min:        min,
		max:        max,
	}
}

func (a *FarmAction) Name() string                            { return "Farm" }
func (a *FarmAction) DelayRange() (time.Duration, time.Duration) { return a.min, a.max }

func (a *FarmAction) Run(_ context.Context, village *game.Village) (Result, error) {
	farmTemplates := a.troops.ActiveFarmTemplates(village)
	if len(farmTemplates) == 0 {
		return Result{Success: true, Message: "no farm templates for current stage", NextRun: 30 * time.Minute}, nil
	}

	body, err := a.client.Get(fmt.Sprintf("/game.php?village=%d&screen=place&mode=units", village.ID))
	if err != nil {
		return Result{}, fmt.Errorf("farm: fetch units: %w", err)
	}
	parser.TryUpdateVillage(body, village)

	allTargets, err := a.targets.All()
	if err != nil {
		return Result{}, fmt.Errorf("farm: load targets: %w", err)
	}

	if len(allTargets) == 0 {
		return Result{Success: true, Message: "no farm targets discovered yet", NextRun: a.cooldown}, nil
	}

	sorted := sortByDistance(allTargets, village.X, village.Y)

	ready := make([]storage.FarmTarget, 0, len(sorted))
	for _, t := range sorted {
		if t.LastAttacked.IsZero() || time.Since(t.LastAttacked) > a.cooldown {
			ready = append(ready, t)
		}
	}

	limit := min(a.maxTargets, len(ready))

	sent := 0
	for _, target := range ready[:limit] {
		// Try each farm template in order until one succeeds (enough units available).
		for _, tmpl := range farmTemplates {
			if !a.hasUnits(village, tmpl) {
				continue
			}
			if err := a.attack(village, target, tmpl); err != nil {
				if errors.Is(err, errTargetBlocked) {
					slog.Info("farm: blocking target permanently", "target", target.GameID)
					if berr := a.targets.BlockTarget(target.GameID); berr != nil {
						slog.Warn("farm: block target failed", "id", target.GameID, "err", berr)
					}
				} else {
					slog.Warn("farm: attack failed", "target", target.GameID, "err", err)
				}
				break
			}
			for unit, count := range tmpl {
				village.Units[unit] -= count
			}
			if err := a.targets.MarkAttacked(target.GameID); err != nil {
				slog.Warn("farm: mark attacked failed", "id", target.GameID, "err", err)
			}
			sent++
			break
		}
	}

	return Result{
		Success: true,
		Message: fmt.Sprintf("sent %d/%d farm attacks", sent, limit),
		NextRun: a.cooldown,
	}, nil
}

func (a *FarmAction) hasUnits(village *game.Village, tmpl map[string]int) bool {
	for unit, need := range tmpl {
		if village.Units[unit] < need {
			return false
		}
	}
	return true
}

func (a *FarmAction) attack(from *game.Village, target storage.FarmTarget, units map[string]int) error {
	// Step 1: GET the rally point pre-attack page to collect hidden form fields.
	preURL := fmt.Sprintf("/game.php?village=%d&screen=place&target=%d", from.ID, target.GameID)
	preHTML, err := a.client.Get(preURL)
	if err != nil {
		return fmt.Errorf("attack %d get: %w", target.GameID, err)
	}

	data := url.Values{}
	for k, v := range parser.ExtractFormFields(preHTML) {
		data.Set(k, v)
	}
	for unit, count := range units {
		data.Set(unit, strconv.Itoa(count))
	}
	data.Set("x", strconv.Itoa(target.X))
	data.Set("y", strconv.Itoa(target.Y))
	data.Set("target_type", "coord")
	data.Set("attack", "Aanvallen")

	// Step 2: POST to confirmation endpoint.
	confirmURL := fmt.Sprintf("/game.php?village=%d&screen=place&try=confirm", from.ID)
	confirmHTML, err := a.client.Post(confirmURL, data)
	if err != nil {
		return fmt.Errorf("attack %d confirm: %w", target.GameID, err)
	}
	if strings.Contains(confirmHTML, `class="error_box"`) {
		return fmt.Errorf("attack %d: %w", target.GameID, errTargetBlocked)
	}

	// Step 3: parse confirmation fields and fire via popup_command AJAX.
	confirmData := url.Values{}
	for k, v := range parser.ExtractFormFields(confirmHTML) {
		if k == "support" {
			continue
		}
		confirmData.Set(k, v)
	}
	confirmData.Set("building", "main")
	confirmData.Set("h", a.client.LastH())
	if confirmData.Get("x") == "" {
		confirmData.Set("x", strconv.Itoa(target.X))
	}

	sendURL := fmt.Sprintf("/game.php?village=%d&screen=place&ajaxaction=popup_command", from.ID)
	sendResp, err := a.client.PostAjax(sendURL, confirmData)
	if err != nil {
		return fmt.Errorf("attack %d send: %w", target.GameID, err)
	}
	slog.Debug("farm: send response", "village", from.Name, "target", target.GameID, "response", truncate(sendResp, 200))
	if errMsg := parser.ExtractServerError(sendResp); errMsg != "" {
		return fmt.Errorf("attack %d: %s", target.GameID, errMsg)
	}
	return nil
}

func sortByDistance(targets []storage.FarmTarget, fromX, fromY int) []storage.FarmTarget {
	dist := func(t storage.FarmTarget) float64 {
		return math.Sqrt(math.Pow(float64(t.X-fromX), 2) + math.Pow(float64(t.Y-fromY), 2))
	}
	sorted := make([]storage.FarmTarget, len(targets))
	copy(sorted, targets)
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && dist(sorted[j]) < dist(sorted[j-1]); j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}
	return sorted
}
