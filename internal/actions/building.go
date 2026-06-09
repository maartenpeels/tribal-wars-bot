package actions

import (
	"bufio"
	"context"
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

const buildFallbackDelay = 5 * time.Minute

type buildingStep struct {
	Building        string
	Level           int
	triggerBuilding string // non-empty only for storage sentinels
}

// BuildAction upgrades buildings following a template.
type BuildAction struct {
	client       *httpclient.Client
	steps        []buildingStep
	maxLookahead int
	nothingDelay time.Duration
	min, max     time.Duration
}

func NewBuildAction(client *httpclient.Client, templatePath string, maxLookahead int, nothingDelay, min, max time.Duration) (*BuildAction, error) {
	steps, err := loadBuildingTemplate(templatePath)
	if err != nil {
		return nil, err
	}
	return &BuildAction{client: client, steps: steps, maxLookahead: maxLookahead, nothingDelay: nothingDelay, min: min, max: max}, nil
}

// loadBuildingTemplate parses a plain-text template: one "building level" per line.
// Lines starting with # and blank lines are ignored.
func loadBuildingTemplate(path string) ([]buildingStep, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("build template %q: %w", path, err)
	}
	defer f.Close()

	var steps []buildingStep
	scanner := bufio.NewScanner(f)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) != 2 {
			return nil, fmt.Errorf("build template %q line %d: expected \"building level\", got %q", path, lineNum, line)
		}
		level, err := strconv.Atoi(parts[1])
		if err != nil {
			return nil, fmt.Errorf("build template %q line %d: invalid level %q", path, lineNum, parts[1])
		}
		steps = append(steps, buildingStep{Building: parts[0], Level: level})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("build template %q: %w", path, err)
	}
	return steps, nil
}

func (a *BuildAction) Name() string { return "Build" }

func (a *BuildAction) DelayRange() (time.Duration, time.Duration) { return a.min, a.max }

func (a *BuildAction) Run(_ context.Context, village *game.Village) (Result, error) {
	body, err := a.client.Get(fmt.Sprintf("/game.php?village=%d&screen=main", village.ID))
	if err != nil {
		return Result{}, fmt.Errorf("build: fetch main screen: %w", err)
	}

	// If a build is already in progress, wait for it to finish.
	if remaining := parser.ExtractNextTimer(body); remaining > 0 {
		slog.Debug("build in progress, sleeping", "village", village.Name, "remaining", remaining.Round(time.Second))
		return Result{Success: true, NextRun: remaining + 5*time.Second}, nil
	}

	parser.TryUpdateVillage(body, village)

	costs, err := parser.ExtractBuildingCosts(body)
	if err != nil {
		return Result{}, fmt.Errorf("build: parse costs: %w", err)
	}

	step, reason := a.nextStep(village, costs)
	if step == nil {
		slog.Debug("nothing to build, sleeping", "village", village.Name, "delay", a.nothingDelay, "reason", reason)
		return Result{Success: true, NextRun: a.nothingDelay}, nil
	}

	path := fmt.Sprintf(
		"/game.php?village=%d&screen=main&action=upgrade_building&id=%s&type=main&h=%s",
		village.ID, step.Building, a.client.LastH(),
	)
	slog.Debug("build: POST upgrade", "village", village.Name, "url", path, "building", step.Building)
	resp, err := a.client.Post(path, url.Values{})
	if err != nil {
		return Result{}, fmt.Errorf("build %s: %w", step.Building, err)
	}
	if errMsg := parser.ExtractServerError(resp); errMsg != "" {
		return Result{NextRun: a.nothingDelay}, fmt.Errorf("build %s: %s", step.Building, errMsg)
	}

	nextRun := parser.ExtractNextTimer(resp)
	if nextRun == 0 {
		nextRun = buildFallbackDelay
	}
	slog.Debug("build: queued, next check", "village", village.Name, "building", step.Building, "next_run", nextRun.Round(time.Second))

	return Result{
		Success: true,
		Message: fmt.Sprintf("upgrading %s to level %d", step.Building, village.Buildings[step.Building]+1),
		NextRun: nextRun + 5*time.Second,
	}, nil
}

// nextStep selects the next building to construct.
//
//   - Farm auto-insert: if free pop < 20% of pop_max, upgrade farm first.
//   - Storage auto-insert: if the next build costs more than storage capacity, upgrade storage first.
//   - Lookahead: if the next unmet step can't be built (prereqs or resources),
//     look up to maxLookahead steps ahead for something that can.
//   - Returns nil when nothing in the lookahead window is buildable → 15-min wait.
// canAfford reports whether the village has enough resources to pay cost.
func canAfford(cost parser.BuildingInfo, v *game.Village) bool {
	return cost.CanBuild &&
		cost.Wood <= v.Resources.Wood &&
		cost.Stone <= v.Resources.Stone &&
		cost.Iron <= v.Resources.Iron
}

// candidates returns the priority-ordered list of steps to consider, including
// auto-inserted farm and storage upgrades. Every entry still needs to pass the
// canAfford check before being submitted.
func (a *BuildAction) candidates(village *game.Village) []buildingStep {
	var out []buildingStep

	// Farm auto-insert: free pop < 20% of pop_max.
	if village.PopMax > 0 && (village.PopMax-village.Population) < village.PopMax/5 {
		if village.Buildings["farm"] < 30 {
			out = append(out, buildingStep{Building: "farm", Level: village.Buildings["farm"] + 1})
		}
	}

	lookahead := 0
	for i := range a.steps {
		s := a.steps[i]
		if village.Buildings[s.Building] >= s.Level {
			continue
		}
		if lookahead >= a.maxLookahead {
			break
		}
		lookahead++

		// Storage auto-insert: emit a storage upgrade before any step whose
		// cost exceeds current storage capacity.
		if village.Buildings["storage"] < 30 {
			// We don't have the cost yet here; the caller will look it up.
			// Mark with level 0 as a sentinel — resolved in nextStep.
			out = append(out, buildingStep{Building: "storage", Level: 0, triggerBuilding: s.Building})
		}

		out = append(out, s)
	}

	return out
}

func (a *BuildAction) nextStep(village *game.Village, costs map[string]parser.BuildingInfo) (*buildingStep, string) {
	var firstAffordable *buildingStep
	var firstAffordableCost *parser.BuildingInfo
	hasUnmet := false

	for _, candidate := range a.candidates(village) {
		c := candidate

		// Resolve storage sentinel: only emit if the trigger building actually
		// costs more than the current storage capacity.
		if c.Building == "storage" && c.Level == 0 {
			triggerCost, ok := costs[c.triggerBuilding]
			if !ok || (triggerCost.Wood <= village.Storage && triggerCost.Stone <= village.Storage && triggerCost.Iron <= village.Storage) {
				continue
			}
			c.Level = village.Buildings["storage"] + 1
		}

		cost, ok := costs[c.Building]
		if !ok || !cost.CanBuild {
			continue
		}
		hasUnmet = true

		if firstAffordable == nil {
			firstAffordable = &c
			firstAffordableCost = &cost
		}

		if canAfford(cost, village) {
			return &c, ""
		}
	}

	if !hasUnmet {
		return nil, "template complete"
	}
	if firstAffordable != nil {
		c := firstAffordableCost
		r := village.Resources
		return nil, fmt.Sprintf("waiting for resources to build %s lvl %d (need %d/%d/%d, have %d/%d/%d)",
			firstAffordable.Building, firstAffordable.Level,
			c.Wood, c.Stone, c.Iron,
			r.Wood, r.Stone, r.Iron,
		)
	}
	return nil, "prereqs not met within lookahead"
}
