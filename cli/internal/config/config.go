package config

import (
	"encoding/json"
	"os"
	"path/filepath"

	"iridium/internal/theme"
)

type Config struct {
	Theme      string `json:"theme"`
	ThemeFile  string `json:"theme_file"`
	BackendURL string `json:"backend_url"`
	ClientID   string `json:"client_id"`
	ClientSec  string `json:"client_secret"`
	Demo       bool   `json:"demo"`
}

func Dir() string {
	if x := os.Getenv("IRIDIUM_CONFIG_DIR"); x != "" {
		return x
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "iridium")
}

func Load() Config {
	cfg := Config{Theme: "monochrome", BackendURL: "http://localhost:8081"}
	raw, err := os.ReadFile(filepath.Join(Dir(), "config.json"))
	if err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	if cfg.BackendURL == "" {
		cfg.BackendURL = "http://localhost:8081"
	}
	if v := os.Getenv("IRIDIUM_THEME"); v != "" {
		cfg.Theme = v
	}
	if v := os.Getenv("IRIDIUM_THEME_FILE"); v != "" {
		cfg.ThemeFile = v
	}
	if v := os.Getenv("IRIDIUM_BACKEND"); v != "" {
		cfg.BackendURL = v
	}
	if v := os.Getenv("GOOGLE_CLIENT_ID"); v != "" {
		cfg.ClientID = v
	}
	if v := os.Getenv("GOOGLE_CLIENT_SECRET"); v != "" {
		cfg.ClientSec = v
	}
	if os.Getenv("IRIDIUM_DEMO") == "1" {
		cfg.Demo = true
	}
	return cfg
}

func (c Config) ResolveTheme() (theme.Theme, error) {
	if c.ThemeFile != "" {
		return theme.LoadFile(c.ThemeFile)
	}
	return theme.Named(c.Theme)
}

func TokenPath() string { return filepath.Join(Dir(), "token.json") }

func SessionPath() string { return filepath.Join(Dir(), "session.json") }

func EnsureDir() error { return os.MkdirAll(Dir(), 0o700) }
