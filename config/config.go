package config

import (
	"fmt"
	"os"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Server      ServerConfig      `toml:"server"`
	UI          UIConfig          `toml:"ui"`
	Building    BuildingConfig    `toml:"building"`
	Troops      TroopsConfig      `toml:"troops"`
	Scavenging  ScavengingConfig  `toml:"scavenging"`
	Farming     FarmingConfig     `toml:"farming"`
	Engine      EngineConfig      `toml:"engine"`
}

type UIConfig struct {
	Debug bool `toml:"debug"`
}

type ServerConfig struct {
	URL            string `toml:"url"`
	RequestDelayMs int    `toml:"request_delay_ms"`
}

type BuildingConfig struct {
	Template            string     `toml:"template"`
	MaxLookahead        int        `toml:"max_lookahead"`
	NothingDelayMinutes int        `toml:"nothing_delay_minutes"`
	Delays              DelayRange `toml:"delays"`
}

type TroopsConfig struct {
	Template             string     `toml:"template"`
	FallbackDelayMinutes int        `toml:"fallback_delay_minutes"`
	Delays               DelayRange `toml:"delays"`
}

type ScavengingConfig struct {
	Template             string     `toml:"template"`
	FallbackDelayMinutes int        `toml:"fallback_delay_minutes"`
	Delays               DelayRange `toml:"delays"`
}

type FarmingConfig struct {
	Radius               int        `toml:"radius"`
	MinPoints            int        `toml:"min_points"`
	MaxPoints            int        `toml:"max_points"`
	MaxTargets           int        `toml:"max_targets"`
	CooldownMinutes      int        `toml:"cooldown_minutes"`
	ReportSyncMinutes    int        `toml:"report_sync_minutes"`
	ReportLookback       int        `toml:"report_lookback"`
	LootHighThreshold    int        `toml:"loot_high_threshold"`
	LootLowThreshold     int        `toml:"loot_low_threshold"`
	CooldownHighMult     float64    `toml:"cooldown_high_multiplier"`
	CooldownLowMult      float64    `toml:"cooldown_low_multiplier"`
	Delays               DelayRange `toml:"delays"`
}

type EngineConfig struct {
	VillageSyncMinutes int `toml:"village_sync_minutes"`
}

type DelayRange struct {
	MinSeconds int `toml:"min_seconds"`
	MaxSeconds int `toml:"max_seconds"`
}

func Load(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open config %q: %w", path, err)
	}
	defer f.Close()

	var cfg Config
	if _, err := toml.NewDecoder(f).Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse config %q: %w", path, err)
	}
	if cfg.Server.URL == "" {
		return nil, fmt.Errorf("config: server.url is required")
	}
	applyDefaults(&cfg)
	return &cfg, nil
}

func applyDefaults(cfg *Config) {
	if cfg.Server.RequestDelayMs == 0 {
		cfg.Server.RequestDelayMs = 1000
	}
	if cfg.Building.Template == "" {
		cfg.Building.Template = "templates/building/basic.txt"
	}
	if cfg.Building.MaxLookahead == 0 {
		cfg.Building.MaxLookahead = 2
	}
	if cfg.Building.NothingDelayMinutes == 0 {
		cfg.Building.NothingDelayMinutes = 15
	}
	if cfg.Troops.Template == "" {
		cfg.Troops.Template = "templates/troops/basic.json"
	}
	if cfg.Troops.FallbackDelayMinutes == 0 {
		cfg.Troops.FallbackDelayMinutes = 10
	}
	if cfg.Scavenging.Template == "" {
		cfg.Scavenging.Template = "templates/scavenging/default.toml"
	}
	if cfg.Scavenging.FallbackDelayMinutes == 0 {
		cfg.Scavenging.FallbackDelayMinutes = 60
	}
	if cfg.Engine.VillageSyncMinutes == 0 {
		cfg.Engine.VillageSyncMinutes = 30
	}
	if cfg.Farming.Radius == 0 {
		cfg.Farming.Radius = 20
	}
	if cfg.Farming.MaxPoints == 0 {
		cfg.Farming.MaxPoints = 500
	}
	if cfg.Farming.MaxTargets == 0 {
		cfg.Farming.MaxTargets = 15
	}
	if cfg.Farming.CooldownMinutes == 0 {
		cfg.Farming.CooldownMinutes = 30
	}
	if cfg.Farming.ReportSyncMinutes == 0 {
		cfg.Farming.ReportSyncMinutes = 15
	}
	if cfg.Farming.ReportLookback == 0 {
		cfg.Farming.ReportLookback = 5
	}
	if cfg.Farming.LootHighThreshold == 0 {
		cfg.Farming.LootHighThreshold = 500
	}
	if cfg.Farming.LootLowThreshold == 0 {
		cfg.Farming.LootLowThreshold = 100
	}
	if cfg.Farming.CooldownHighMult == 0 {
		cfg.Farming.CooldownHighMult = 0.5
	}
	if cfg.Farming.CooldownLowMult == 0 {
		cfg.Farming.CooldownLowMult = 2.0
	}
}
