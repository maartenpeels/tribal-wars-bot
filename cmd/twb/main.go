package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/maartenpeels/tribal-wars-bot/config"
	"github.com/maartenpeels/tribal-wars-bot/internal/actions"
	"github.com/maartenpeels/tribal-wars-bot/internal/client/auth"
	httpclient "github.com/maartenpeels/tribal-wars-bot/internal/client/http"
	"github.com/maartenpeels/tribal-wars-bot/internal/engine"
	"github.com/maartenpeels/tribal-wars-bot/internal/scheduler"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage"
	"github.com/maartenpeels/tribal-wars-bot/internal/storage/repositories"
	"github.com/maartenpeels/tribal-wars-bot/internal/ui"
	"github.com/maartenpeels/tribal-wars-bot/internal/ui/views"
)

func main() {
	configPath := flag.String("config", "config.toml", "path to config file")
	dbPath := flag.String("db", "tribal-wars.db", "path to SQLite database")
	setCookie := flag.String("set-cookie", "", "store a browser cookie into the database and exit")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	db, err := storage.Open(*dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "db error: %v\n", err)
		os.Exit(1)
	}

	sessions := repositories.NewSessionRepository(db)
	villages := repositories.NewVillageRepository(db)
	farmTargets := repositories.NewFarmTargetRepository(db)
	farmReports := repositories.NewFarmReportRepository(db)

	if *setCookie != "" {
		if err := sessions.Save(&storage.Session{
			Cookie:    *setCookie,
			ExpiresAt: time.Now().Add(30 * 24 * time.Hour),
		}); err != nil {
			fmt.Fprintf(os.Stderr, "save cookie: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Cookie saved.")
		return
	}

	client, err := httpclient.New(cfg.Server.URL, time.Duration(cfg.Server.RequestDelayMs)*time.Millisecond)
	if err != nil {
		fmt.Fprintf(os.Stderr, "http client: %v\n", err)
		os.Exit(1)
	}

	if err := auth.NewCookieAuth(sessions).Authenticate(client); err != nil {
		fmt.Fprintf(os.Stderr, "auth: %v\n", err)
		os.Exit(1)
	}

	sec := func(n int) time.Duration { return time.Duration(n) * time.Second }
	min := func(n int) time.Duration { return time.Duration(n) * time.Minute }

	b := cfg.Building
	buildAction, err := actions.NewBuildAction(
		client,
		b.Template,
		b.MaxLookahead,
		min(b.NothingDelayMinutes),
		sec(b.Delays.MinSeconds),
		sec(b.Delays.MaxSeconds),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "build action: %v\n", err)
		os.Exit(1)
	}

	t := cfg.Troops
	troopsAction, err := actions.NewTroopsAction(
		client,
		t.Template,
		min(t.FallbackDelayMinutes),
		sec(t.Delays.MinSeconds),
		sec(t.Delays.MaxSeconds),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "troops action: %v\n", err)
		os.Exit(1)
	}

	s := cfg.Scavenging
	scavengeAction, err := actions.NewScavengeAction(
		client,
		s.Template,
		min(s.FallbackDelayMinutes),
		sec(s.Delays.MinSeconds),
		sec(s.Delays.MaxSeconds),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "scavenge action: %v\n", err)
		os.Exit(1)
	}

	f := cfg.Farming
	farmAction := actions.NewFarmAction(
		client,
		farmTargets,
		farmReports,
		troopsAction,
		f.MaxTargets,
		min(f.CooldownMinutes),
		f.ReportLookback,
		f.LootHighThreshold,
		f.LootLowThreshold,
		f.CooldownHighMult,
		f.CooldownLowMult,
		sec(f.Delays.MinSeconds),
		sec(f.Delays.MaxSeconds),
	)

	reportSyncAction := actions.NewReportSyncAction(client, farmTargets, farmReports)

	authNeeded := make(chan struct{}, 1)
	newCookie := make(chan string, 1)
	authDone := make(chan struct{}, 1)

	sched := scheduler.New(256, villages)
	discoverer := engine.NewDiscoverer(client, villages)
	mapDiscoverer := engine.NewMapDiscoverer(client, farmTargets, engine.MapDiscoveryConfig{
		Radius:    f.Radius,
		MinPoints: f.MinPoints,
		MaxPoints: f.MaxPoints,
	})
	eng := engine.New(
		discoverer,
		mapDiscoverer,
		sched,
		villages,
		[]actions.Action{buildAction, troopsAction, scavengeAction, farmAction},
		reportSyncAction,
		min(f.ReportSyncMinutes),
		min(cfg.Engine.VillageSyncMinutes),
		authNeeded,
		authDone,
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		for cookie := range newCookie {
			if err := sessions.Save(&storage.Session{
				Cookie:    cookie,
				ExpiresAt: time.Now().Add(30 * 24 * time.Hour),
			}); err != nil {
				slog.Error("save cookie failed", "err", err)
			}
			if err := client.SetCookie(cookie); err != nil {
				slog.Error("apply cookie failed", "err", err)
			}
			select {
			case authDone <- struct{}{}:
			default:
			}
		}
	}()

	go sched.Run(ctx)
	go eng.Run(ctx)

	logCh := make(chan views.LogEntry, 256)
	slog.SetDefault(slog.New(ui.NewTUIHandler(logCh)))

	rootModel := ui.NewModel(newCookie, cfg.UI.Debug)
	p := tea.NewProgram(rootModel, tea.WithAltScreen())
	go ui.NewDispatcher(sched.Events(), eng.Updates(), logCh, authNeeded).Run(ctx, p)

	slog.Info("starting TUI")
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "TUI error: %v\n", err)
		os.Exit(1)
	}
}
