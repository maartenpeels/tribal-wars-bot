package actions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	httpclient "github.com/maartenpeels/tribal-wars-bot/internal/client/http"
	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage/repositories"
)

var errTargetBlocked = errors.New("target blocked by server")

// FarmTemplateSource provides the active farming unit maps for a village's current stage.
type FarmTemplateSource interface {
	ActiveFarmTemplates(village *game.Village) []map[string]int
}

// FarmAction sends farming attacks against barbarian villages stored in the DB.
type FarmAction struct {
	client            *httpclient.Client
	targets           *repositories.FarmTargetRepository
	reports           *repositories.FarmReportRepository
	troops            FarmTemplateSource
	maxTargets        int
	cooldown          time.Duration
	reportLookback    int
	lootHighThreshold int
	lootLowThreshold  int
	cooldownHighMult  float64
	cooldownLowMult   float64
	min, max          time.Duration
}

func NewFarmAction(
	client *httpclient.Client,
	targets *repositories.FarmTargetRepository,
	reports *repositories.FarmReportRepository,
	troops FarmTemplateSource,
	maxTargets int,
	cooldown time.Duration,
	reportLookback, lootHighThreshold, lootLowThreshold int,
	cooldownHighMult, cooldownLowMult float64,
	min, max time.Duration,
) *FarmAction {
	return &FarmAction{
		client:            client,
		targets:           targets,
		reports:           reports,
		troops:            troops,
		maxTargets:        maxTargets,
		cooldown:          cooldown,
		reportLookback:    reportLookback,
		lootHighThreshold: lootHighThreshold,
		lootLowThreshold:  lootLowThreshold,
		cooldownHighMult:  cooldownHighMult,
		cooldownLowMult:   cooldownLowMult,
		min:               min,
		max:               max,
	}
}

func (a *FarmAction) Name() string                               { return "Farm" }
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

	reportsByTarget := make(map[int64][]storage.FarmReport, len(allTargets))
	for _, t := range allTargets {
		reps, err := a.reports.LatestForTarget(t.GameID, a.reportLookback)
		if err != nil {
			slog.Warn("farm: load reports failed", "target", t.GameID, "err", err)
		}
		reportsByTarget[t.GameID] = reps
	}

	ranked := RankTargets(allTargets, reportsByTarget, a.cooldown,
		a.lootHighThreshold, a.lootLowThreshold, a.cooldownHighMult, a.cooldownLowMult)

	limit := min(a.maxTargets, len(ranked))

	sent := 0
	for _, target := range ranked[:limit] {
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

// RankTargets sorts farm targets by nextAvailable time ascending (most overdue first).
// Exported for testing.
func RankTargets(
	targets []storage.FarmTarget,
	reportsByTarget map[int64][]storage.FarmReport,
	cooldown time.Duration,
	lootHighThreshold, lootLowThreshold int,
	cooldownHighMult, cooldownLowMult float64,
) []storage.FarmTarget {
	type ranked struct {
		t    storage.FarmTarget
		next time.Time
	}
	rs := make([]ranked, len(targets))
	for i, t := range targets {
		mult := tierMultiplier(lootTier(reportsByTarget[t.GameID], lootHighThreshold, lootLowThreshold),
			cooldownHighMult, cooldownLowMult)
		next := t.LastAttacked.Add(time.Duration(float64(cooldown) * mult))
		rs[i] = ranked{t, next}
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].next.Before(rs[j].next) })
	out := make([]storage.FarmTarget, len(rs))
	for i, r := range rs {
		out[i] = r.t
	}
	return out
}

type lootTierVal int

const (
	tierLow lootTierVal = iota
	tierNormal
	tierHigh
)

func lootTier(reports []storage.FarmReport, highThreshold, lowThreshold int) lootTierVal {
	if len(reports) == 0 {
		return tierNormal
	}
	var total int
	for _, r := range reports {
		total += r.LootWood + r.LootClay + r.LootIron
	}
	avg := total / len(reports)
	switch {
	case avg >= highThreshold:
		return tierHigh
	case avg < lowThreshold:
		return tierLow
	default:
		return tierNormal
	}
}

func tierMultiplier(tier lootTierVal, highMult, lowMult float64) float64 {
	switch tier {
	case tierHigh:
		return highMult
	case tierLow:
		return lowMult
	default:
		return 1.0
	}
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

	confirmURL := fmt.Sprintf("/game.php?village=%d&screen=place&try=confirm", from.ID)
	confirmHTML, err := a.client.Post(confirmURL, data)
	if err != nil {
		return fmt.Errorf("attack %d confirm: %w", target.GameID, err)
	}
	if strings.Contains(confirmHTML, `class="error_box"`) {
		return fmt.Errorf("attack %d: %w", target.GameID, errTargetBlocked)
	}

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
