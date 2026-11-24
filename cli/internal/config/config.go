package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"iridium/internal/theme"
)

type Config struct {
	Theme     string `json:"theme"`
	ThemeFile string `json:"theme_file"`
	ClientID  string `json:"client_id"`
	ClientSec string `json:"client_secret"`
	Backend   string `json:"backend"`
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
	cfg := Config{Theme: "monochrome-accent"}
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
	if v := os.Getenv("IRIDIUM_BACKEND"); v != "" {
		cfg.Backend = v
	}
	if cfg.Backend == "" {
		cfg.Backend = "https://api.iridium.email"
	}
	return cfg
}

func (c Config) ResolveTheme() (theme.Theme, error) {
	if c.ThemeFile != "" {
		return theme.LoadFile(c.ThemeFile)
	}
	return theme.Named(c.Theme)
}

func TokenPath() string   { return filepath.Join(Dir(), "token.json") }
func SessionPath() string { return filepath.Join(Dir(), "session.json") }

func MailDir() string { return filepath.Join(Dir(), "mail") }

func MailboxPath(email string) string {
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_', r == '@':
			return r
		default:
			return '_'
		}
	}, strings.ToLower(email))
	if safe == "" {
		safe = "account"
	}
	return filepath.Join(MailDir(), safe+".db")
}

func EnsureDir() error { return os.MkdirAll(Dir(), 0o700) }
