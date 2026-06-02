package actions

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/PuerkitoBio/goquery"
	httpclient "github.com/maartenpeels/tribal-wars-bot/internal/client/http"
	"github.com/maartenpeels/tribal-wars-bot/internal/client/parser"
	"github.com/maartenpeels/tribal-wars-bot/internal/game"
)

type scavengeTemplate struct {
	Units []string `toml:"units"`
}

// ScavengeAction sends idle troops on the best available scavenging option.
type ScavengeAction struct {
	client   *httpclient.Client
	units    []string
	fallback time.Duration
	min, max time.Duration
}

func NewScavengeAction(client *httpclient.Client, templatePath string, fallback, min, max time.Duration) (*ScavengeAction, error) {
	data, err := os.ReadFile(templatePath)
	if err != nil {
		return nil, fmt.Errorf("scavenge template %q: %w", templatePath, err)
	}
	var tmpl scavengeTemplate
	if err := toml.Unmarshal(data, &tmpl); err != nil {
		return nil, fmt.Errorf("scavenge template %q: %w", templatePath, err)
	}
	return &ScavengeAction{client: client, units: tmpl.Units, fallback: fallback, min: min, max: max}, nil
}

func (a *ScavengeAction) Name() string                            { return "Scavenge" }
func (a *ScavengeAction) DelayRange() (time.Duration, time.Duration) { return a.min, a.max }

func (a *ScavengeAction) Run(_ context.Context, village *game.Village) (Result, error) {
	path := fmt.Sprintf("/game.php?village=%d&screen=place&mode=scavenge", village.ID)
	body, err := a.client.Get(path)
	if err != nil {
		return Result{}, fmt.Errorf("scavenge: fetch page: %w", err)
	}

	parser.TryUpdateVillage(body, village)

	if remaining := parser.ExtractNextTimer(body); remaining > 0 {
		slog.Debug("scavenge in progress, sleeping", "village", village.Name, "remaining", remaining.Round(time.Second))
		return Result{Success: true, NextRun: remaining + 30*time.Second}, nil
	}

	optionID, err := a.bestOption(body)
	if err != nil || optionID == "" {
		return Result{Success: true, NextRun: a.fallback}, nil
	}

	data := url.Values{
		"option": {optionID},
		"h":      {a.client.LastH()},
	}
	for _, unit := range a.units {
		if count := village.Units[unit]; count > 0 {
			data.Set(unit, strconv.Itoa(count))
		}
	}

	submitPath := fmt.Sprintf("/game.php?village=%d&screen=place&mode=scavenge&action=start", village.ID)
	slog.Debug("scavenge: POST submit", "village", village.Name, "url", submitPath, "option", optionID, "units", data.Encode())
	resp, err := a.client.Post(submitPath, data)
	if err != nil {
		return Result{}, fmt.Errorf("scavenge: submit: %w", err)
	}
	slog.Debug("scavenge: submit response", "village", village.Name, "response", truncate(resp, 200))
	if errMsg := parser.ExtractServerError(resp); errMsg != "" {
		return Result{}, fmt.Errorf("scavenge: %s", errMsg)
	}

	nextRun := parser.ExtractNextTimer(resp)
	if nextRun == 0 {
		nextRun = a.fallback
	}
	slog.Debug("scavenge: sent, next check", "village", village.Name, "option", optionID, "next_run", nextRun.Round(time.Second))

	return Result{
		Success: true,
		Message: fmt.Sprintf("scavenging option %s", optionID),
		NextRun: nextRun + 30*time.Second,
	}, nil
}

func (a *ScavengeAction) bestOption(html string) (string, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return "", err
	}
	var best string
	doc.Find(".scavenge-option:not(.locked) button[data-option]").Each(func(_ int, s *goquery.Selection) {
		if id, ok := s.Attr("data-option"); ok {
			best = id
		}
	})
	return best, nil
}
