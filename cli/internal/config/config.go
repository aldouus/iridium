package config

import (
	"encoding/json"
	"os"
	"path/filepath"

	"iridium/internal/theme"
)

type Config struct {
	Theme     string `json:"theme"`
	ThemeFile string `json:"theme_file"`
	ClientID  string `json:"client_id"`
	ClientSec string `json:"client_secret"`
	Mailbox   string `json:"mailbox"`
	Demo      bool   `json:"demo"`
}

func Dir() string {
	if x := os.Getenv("IRIDIUM_CONFIG_DIR"); x != "" {
		return x
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "iridium")
}

func Load() Config {
	cfg := Config{Theme: "monochrome"}
	raw, err := os.ReadFile(filepath.Join(Dir(), "config.json"))
	if err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	if v := os.Getenv("IRIDIUM_THEME"); v != "" {
		cfg.Theme = v
	}
	if v := os.Getenv("IRIDIUM_THEME_FILE"); v != "" {
		cfg.ThemeFile = v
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

func EnsureDir() error { return os.MkdirAll(Dir(), 0o700) }

func SaveMailbox(email string) error {
	if err := EnsureDir(); err != nil {
		return err
	}
	path := filepath.Join(Dir(), "config.json")
	cfg := Config{}
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	cfg.Mailbox = email
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}
