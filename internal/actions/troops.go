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

// screenGetURL maps template screen keys to the game screen used for the GET request.
// The train page (screen=train) shows affordability counts; other screens use their own name.
var screenGetURL = map[string]string{
	"barracks": "train",
}

// screenMode maps template screen keys to the mode parameter for the training AJAX POST.
var screenMode = map[string]string{
	"barracks": "train",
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

		getScreen := screenGetURL[screen]
		if getScreen == "" {
			getScreen = screen
		}
		body, err := a.client.Get(fmt.Sprintf("/game.php?village=%d&screen=%s", village.ID, getScreen))
		if err != nil {
			slog.Warn("troops: fetch screen failed", "screen", screen, "err", err)
			continue
		}

		parser.TryUpdateVillage(body, village)

		unitTotals := parser.ExtractTrainUnitCounts(body)
		needed := troopsNeeded(unitTotals, targets)
		if len(needed) == 0 {
			continue
		}

		capacity := parser.ExtractTrainCapacity(body)
		queued := make(map[string]int)
		data := url.Values{}
		for unit, count := range needed {
			canQueue := min(count, capacity[unit])
			if canQueue <= 0 {
				continue
			}
			queued[unit] = canQueue
			data.Set("units["+unit+"]", strconv.Itoa(canQueue))
		}
		if len(data) == 0 {
			slog.Debug("troops: nothing affordable to queue", "village", village.Name, "screen", screen)
			continue
		}

		data.Set("h", a.client.LastH())
		postMode := screenMode[screen]
		if postMode == "" {
			postMode = screen
		}
		postURL := fmt.Sprintf("/game.php?village=%d&screen=%s&ajaxaction=train&mode=%s", village.ID, screen, postMode)
		resp, err := a.client.PostAjax(postURL, data)
		if err != nil {
			return Result{}, fmt.Errorf("troops: train on %s: %w", screen, err)
		}
		if errMsg := parser.ExtractServerError(resp); errMsg != "" {
			slog.Warn("troops: server rejected training", "village", village.Name, "screen", screen, "error", errMsg)
			msgs = append(msgs, fmt.Sprintf("%s failed: %s", screen, errMsg))
			continue
		}

		next := parser.ExtractNextTimer(resp)
		if next == 0 {
			next = a.fallback
		}
		if minNext == 0 || next < minNext {
			minNext = next
		}

		var sb strings.Builder
		for unit, count := range queued {
			fmt.Fprintf(&sb, "%dx%s ", count, unit)
		}
		msgs = append(msgs, fmt.Sprintf("%s: %s", screen, strings.TrimSpace(sb.String())))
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
