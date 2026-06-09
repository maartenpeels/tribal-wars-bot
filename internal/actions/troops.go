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
	Upgrades map[string]int            `json:"upgrades"` // unit → target smith level
	Build    map[string]map[string]int `json:"build"`    // screen → unit → target count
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
	stage, upgrades := a.activeStage(village)
	if stage == nil {
		return Result{Success: true, NextRun: a.fallback, Message: "no stage unlocked yet"}, nil
	}

	var smithData map[string]parser.SmithUnit

	if len(upgrades) > 0 {
		smithBody, err := a.client.Get(fmt.Sprintf("/game.php?village=%d&screen=smith", village.ID))
		if err != nil {
			slog.Warn("troops: fetch smith failed", "village", village.Name, "err", err)
		} else {
			smithData = parser.ParseSmithData(smithBody)
			if smithData == nil {
				slog.Warn("troops: smith not built yet or data missing", "village", village.Name)
			}

			if parser.ExtractNextTimer(smithBody) == 0 && smithData != nil {
				for unit, targetLevel := range upgrades {
					u, ok := smithData[unit]
					if !ok {
						continue
					}
					if u.Level < targetLevel && u.CanResearch {
						postURL := fmt.Sprintf("/game.php?village=%d&screen=smith&ajaxaction=research", village.ID)
						data := url.Values{}
						data.Set("tech_id", unit)
						data.Set("source", strconv.FormatInt(village.ID, 10))
						data.Set("h", a.client.LastH())
						resp, err := a.client.PostAjax(postURL, data)
						if err != nil {
							slog.Warn("troops: research POST failed", "village", village.Name, "unit", unit, "err", err)
						} else if errMsg := parser.ExtractServerError(resp); errMsg != "" {
							slog.Warn("troops: research rejected", "village", village.Name, "unit", unit, "error", errMsg)
						} else {
							slog.Info("troops: started research/leveling", "village", village.Name, "unit", unit, "from", u.Level, "to", targetLevel)
						}
						break // one research at a time
					}
				}
			}
		}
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

		body, err := a.client.Get(fmt.Sprintf("/game.php?village=%d&screen=%s", village.ID, screen))
		if err != nil {
			slog.Warn("troops: fetch screen failed", "screen", screen, "err", err)
			continue
		}

		parser.TryUpdateVillage(body, village)

		if home, total := parser.ExtractTrainUnitHomeAndTotal(body); len(home) > 0 {
			if village.Units == nil {
				village.Units = make(map[string]int)
			}
			if village.UnitsTotal == nil {
				village.UnitsTotal = make(map[string]int)
			}
			for unit, count := range home {
				village.Units[unit] = count
			}
			for unit, count := range total {
				if count > village.UnitsTotal[unit] {
					village.UnitsTotal[unit] = count
				}
			}
		}

		inQueue := parser.ExtractTrainQueue(body)
		needed := troopsNeeded(village.UnitsTotal, inQueue, targets)

		// Skip units that are in upgrades but not yet researched at the smith.
		if smithData != nil {
			for unit := range needed {
				if upgrades[unit] > 0 {
					if u, ok := smithData[unit]; ok && u.Level == 0 {
						delete(needed, unit)
						slog.Debug("troops: skipping unresearched unit", "village", village.Name, "unit", unit)
					}
				}
			}
		}

		slog.Debug("troops: screen data", "village", village.Name, "screen", screen,
			"unit_totals", village.UnitsTotal, "in_queue", inQueue, "needed", needed)

		if len(needed) == 0 {
			slog.Debug("troops: targets already met", "village", village.Name, "screen", screen)
			continue
		}

		capacity := parser.ExtractTrainCapacity(body)
		slog.Debug("troops: capacity", "village", village.Name, "screen", screen, "capacity", capacity)

		postMode := screenMode[screen]
		if postMode == "" {
			postMode = screen
		}
		postURL := fmt.Sprintf("/game.php?village=%d&screen=%s&ajaxaction=train&mode=%s", village.ID, screen, postMode)

		queued := 0
		for unit, count := range needed {
			canQueue := min(count, capacity[unit])
			if canQueue <= 0 {
				slog.Debug("troops: cannot afford unit", "village", village.Name, "unit", unit, "needed", count, "capacity", capacity[unit])
				continue
			}

			data := url.Values{}
			data.Set("units["+unit+"]", strconv.Itoa(canQueue))
			data.Set("h", a.client.LastH())

			slog.Debug("troops: sending train POST", "village", village.Name, "url", postURL, "unit", unit, "count", canQueue)

			resp, err := a.client.PostAjax(postURL, data)
			if err != nil {
				slog.Warn("troops: train request failed", "village", village.Name, "unit", unit, "err", err)
				continue
			}

			slog.Debug("troops: train response", "village", village.Name, "unit", unit, "response", truncate(resp, 300))

			if errMsg := parser.ExtractServerError(resp); errMsg != "" {
				slog.Warn("troops: server rejected training", "village", village.Name, "unit", unit, "error", errMsg)
				msgs = append(msgs, fmt.Sprintf("%s %s failed: %s", screen, unit, errMsg))
				continue
			}

			if village.UnitsTotal == nil {
				village.UnitsTotal = make(map[string]int)
			}
			village.UnitsTotal[unit] += canQueue
			queued++

			next := parser.ExtractNextTimer(resp)
			if next == 0 {
				next = a.fallback
			}
			if minNext == 0 || next < minNext {
				minNext = next
			}
			msgs = append(msgs, fmt.Sprintf("%s: %dx%s", screen, canQueue, unit))
		}
		if queued == 0 {
			msgs = append(msgs, fmt.Sprintf("%s: need troops, waiting for resources", screen))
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
	stage, _ := a.activeStage(village)
	if stage == nil {
		return nil
	}
	return stage.Farm
}

// activeStage returns the highest unlocked stage and the merged upgrades from
// all unlocked stages. Merging ensures that research targets from earlier stages
// are not skipped when a village advances past them without the bot running.
func (a *TroopsAction) activeStage(village *game.Village) (*troopStage, map[string]int) {
	var active *troopStage
	merged := make(map[string]int)
	for i := range a.stages {
		s := &a.stages[i]
		if village.Buildings[s.Building] >= s.Level {
			active = s
			for unit, level := range s.Upgrades {
				if level > merged[unit] {
					merged[unit] = level
				}
			}
		}
	}
	return active, merged
}

func troopsNeeded(have, inQueue, targets map[string]int) map[string]int {
	needed := make(map[string]int)
	for unit, target := range targets {
		effective := have[unit] + inQueue[unit]
		if effective < target {
			needed[unit] = target - effective
		}
	}
	return needed
}
