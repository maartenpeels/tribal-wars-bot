package config

import (
	"fmt"
	"os"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Server ServerConfig `toml:"server"`
	Delays DelayConfig  `toml:"delays"`
}

type ServerConfig struct {
	URL string `toml:"url"` // e.g. "https://en100.tribalwars.net"
}

type DelayConfig struct {
	Building    DelayRange `toml:"building"`
	Recruitment DelayRange `toml:"recruitment"`
	Scavenging  DelayRange `toml:"scavenging"`
	Farming     DelayRange `toml:"farming"`
}

type DelayRange struct {
	MinSeconds int `toml:"min_seconds"`
	MaxSeconds int `toml:"max_seconds"`
}

// Load reads config from path, returning an error if the file is missing or malformed.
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
	return &cfg, nil
}
