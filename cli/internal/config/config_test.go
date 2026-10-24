package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveThemeFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "theme.json")
	if err := os.WriteFile(p, []byte(`{"name":"x","vars":{"accent":"#abcdef","text":"#111111"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	th, err := Config{ThemeFile: p}.ResolveTheme()
	if err != nil || th.Accent != "#abcdef" {
		t.Fatalf("%+v %v", th, err)
	}
}

func TestLoadEnvOverrides(t *testing.T) {
	t.Setenv("IRIDIUM_CONFIG_DIR", t.TempDir())
	t.Setenv("IRIDIUM_THEME", "monochrome-light")
	t.Setenv("IRIDIUM_DEMO", "1")
	cfg := Load()
	if cfg.Theme != "monochrome-light" || !cfg.Demo {
		t.Fatalf("%+v", cfg)
	}
	th, err := cfg.ResolveTheme()
	if err != nil || th.Name != "monochrome-light" {
		t.Fatalf("%+v %v", th, err)
	}
}

func TestResolveThemePlain(t *testing.T) {
	th, err := Config{Theme: "monochrome", Plain: true}.ResolveTheme()
	if err != nil || !th.Plain || !th.Accessible() {
		t.Fatalf("%+v %v", th, err)
	}
}
