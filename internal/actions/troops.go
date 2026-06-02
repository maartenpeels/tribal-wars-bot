package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	httpclient "github.com/maartenpeels/tribal-wars-bot/internal/client/http"
	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
)

// screenBuilding maps template screen keys to the required building name in village.Buildings.
var screenBuilding = map[string]string{
	"barracks": "barracks",
	"stable":   "stable",
	"garage":   "garage",
}

// screenMode maps template screen keys to the mode parameter for the training AJAX POST.
var screenMode = map[string]string{
	"barracks": "train",
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// extractSnippet returns up to n bytes of s centered around the first occurrence of keyword.
func extractSnippet(s, keyword string, n int) string {
	idx := strings.Index(s, keyword)
	if idx < 0 {
		return "(keyword not found in body)"
	}
	start := max(idx-50, 0)
	end := min(idx+n, len(s))
	return s[start:end]
}

// FarmTemplates is a list of unit maps for farming. It can be unmarshalled from
// either a JSON array or a single JSON object (matching stefan2200/TWB template format).
type FarmTemplates []map[string]int

func (f *FarmTemplates) UnmarshalJSON(data []byte) error {
	var arr []map[string]int
	if err := json.Unmarshal(data, &arr); err == nil {
		*f = arr
		return nil
	}
	var obj map[string]int
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	*f = FarmTemplates{obj}
	return nil
}

type troopStage struct {
	Building string                    `json:"building"`
	Level    int                       `json:"level"`
	Build    map[string]map[string]int `json:"build"` // screen → unit → target count
	Farm     FarmTemplates             `json:"farm"`
}

// TroopsAction trains troops according to a stage-based progression template.
// Each stage unlocks when a specific building reaches the required level.
// The active stage (highest unlocked) determines targets across all screens.
type TroopsAction struct {
	client   *httpclient.Client
	stages   []troopStage
	fallback time.Duration
	min, max time.Duration
}

func NewTroopsAction(client *httpclient.Client, templatePath string, fallback, min, max time.Duration) (*TroopsAction, error) {
	data, err := os.ReadFile(templatePath)
	if err != nil {
		return nil, fmt.Errorf("troops template %q: %w", templatePath, err)
	}
	var stages []troopStage
	if err := json.Unmarshal(data, &stages); err != nil {
		return nil, fmt.Errorf("troops template %q: %w", templatePath, err)
	}
	return &TroopsAction{client: client, stages: stages, fallback: fallback, min: min, max: max}, nil
}

func (a *TroopsAction) Name() string                            { return "Troops" }
func (a *TroopsAction) DelayRange() (time.Duration, time.Duration) { return a.min, a.max }

func (a *TroopsAction) Run(_ context.Context, village *game.Village) (Result, error) {
	stage := a.activeStage(village)
	if stage == nil {
		return Result{Success: true, NextRun: a.fallback, Message: "no stage unlocked yet"}, nil
	}

	var minNext time.Duration
	var msgs []string

	for screen, targets := range stage.Build {
		reqBuilding := screenBuilding[screen]
		if reqBuilding == "" {
			reqBuilding = screen
		}
		if village.Buildings[reqBuilding] == 0 {
			continue
		}

		// GET the building screen directly (e.g. screen=barracks) — Python TWB does the same.
		body, err := a.client.Get(fmt.Sprintf("/game.php?village=%d&screen=%s", village.ID, screen))
		if err != nil {
			slog.Warn("troops: fetch screen failed", "screen", screen, "err", err)
			continue
		}

		parser.TryUpdateVillage(body, village)

		unitTotals := parser.ExtractTrainUnitCounts(body)
		needed := troopsNeeded(unitTotals, targets)

		slog.Info("troops: screen data", "village", village.Name, "screen", screen,
			"unit_totals", unitTotals, "needed", needed)

		if len(needed) == 0 {
			slog.Info("troops: targets already met", "village", village.Name, "screen", screen)
			continue
		}

		capacity := parser.ExtractTrainCapacity(body)
		slog.Info("troops: capacity", "village", village.Name, "screen", screen, "capacity", capacity)
		if len(capacity) == 0 {
			// Log a snippet of the page to diagnose why set_max wasn't found.
			snippet := extractSnippet(body, "set_max", 200)
			slog.Warn("troops: capacity empty - set_max snippet", "village", village.Name, "snippet", snippet)
		}

		postMode := screenMode[screen]
		if postMode == "" {
			postMode = screen
		}
		postURL := fmt.Sprintf("/game.php?village=%d&screen=%s&ajaxaction=train&mode=%s", village.ID, screen, postMode)

		// Send one request per unit type, matching the Python TWB reference.
		for unit, count := range needed {
			canQueue := min(count, capacity[unit])
			if canQueue <= 0 {
				slog.Info("troops: cannot afford unit", "village", village.Name, "unit", unit, "needed", count, "capacity", capacity[unit])
				continue
			}

			data := url.Values{}
			data.Set("units["+unit+"]", strconv.Itoa(canQueue))
			data.Set("h", a.client.LastH())

			slog.Info("troops: sending train POST", "village", village.Name, "url", postURL, "unit", unit, "count", canQueue)

			resp, err := a.client.PostAjax(postURL, data)
			if err != nil {
				slog.Warn("troops: train request failed", "village", village.Name, "unit", unit, "err", err)
				continue
			}

			slog.Info("troops: train response", "village", village.Name, "unit", unit, "response", truncate(resp, 300))

			if errMsg := parser.ExtractServerError(resp); errMsg != "" {
				slog.Warn("troops: server rejected training", "village", village.Name, "unit", unit, "error", errMsg)
				msgs = append(msgs, fmt.Sprintf("%s %s failed: %s", screen, unit, errMsg))
				continue
			}

			next := parser.ExtractNextTimer(resp)
			if next == 0 {
				next = a.fallback
			}
			if minNext == 0 || next < minNext {
				minNext = next
			}
			msgs = append(msgs, fmt.Sprintf("%s: %dx%s", screen, canQueue, unit))
		}
	}

	if minNext == 0 {
		minNext = a.fallback
	}
	msg := "targets met"
	if len(msgs) > 0 {
		msg = strings.Join(msgs, "; ")
	}
	return Result{Success: true, Message: msg, NextRun: minNext + 5*time.Second}, nil
}

// ActiveFarmTemplates returns the farm unit maps for the current village stage.
// Used by FarmAction to determine which units to send.
func (a *TroopsAction) ActiveFarmTemplates(village *game.Village) []map[string]int {
	stage := a.activeStage(village)
	if stage == nil {
		return nil
	}
	return stage.Farm
}

func (a *TroopsAction) activeStage(village *game.Village) *troopStage {
	var active *troopStage
	for i := range a.stages {
		s := &a.stages[i]
		if village.Buildings[s.Building] >= s.Level {
			active = s
		}
	}
	return active
}

func troopsNeeded(have map[string]int, targets map[string]int) map[string]int {
	needed := make(map[string]int)
	for unit, target := range targets {
		if have[unit] < target {
			needed[unit] = target - have[unit]
		}
	}
	return needed
}
