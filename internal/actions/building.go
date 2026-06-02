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
	Building string
	Level    int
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

	step := a.nextStep(village, costs)
	if step == nil {
		slog.Debug("nothing to build, sleeping", "village", village.Name, "delay", a.nothingDelay)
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
	slog.Debug("build: upgrade response", "village", village.Name, "response", truncate(resp, 200))
	if errMsg := parser.ExtractServerError(resp); errMsg != "" {
		return Result{}, fmt.Errorf("build %s: %s", step.Building, errMsg)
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
func (a *BuildAction) nextStep(village *game.Village, costs map[string]parser.BuildingInfo) *buildingStep {
	// Farm auto-insert: free pop < 20% of pop_max.
	if village.PopMax > 0 && (village.PopMax-village.Population) < village.PopMax/5 {
		if village.Buildings["farm"] < 30 {
			return &buildingStep{Building: "farm", Level: village.Buildings["farm"] + 1}
		}
	}

	lookahead := 0
	for i := range a.steps {
		s := &a.steps[i]
		if village.Buildings[s.Building] >= s.Level {
			continue // already satisfied
		}
		if lookahead >= a.maxLookahead {
			break
		}
		lookahead++

		cost, ok := costs[s.Building]
		if !ok || !cost.CanBuild {
			continue // prereqs not met, look ahead
		}

		// Storage auto-insert: next build costs more than storage can hold.
		if cost.Wood > village.Storage || cost.Stone > village.Storage || cost.Iron > village.Storage {
			if village.Buildings["storage"] < 30 {
				return &buildingStep{Building: "storage", Level: village.Buildings["storage"] + 1}
			}
		}

		// Check if we can afford it right now.
		if cost.Wood <= village.Resources.Wood &&
			cost.Stone <= village.Resources.Stone &&
			cost.Iron <= village.Resources.Iron {
			return s
		}
		// Not enough resources — look ahead for something cheaper.
	}
	return nil
}
