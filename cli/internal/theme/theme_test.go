package theme

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNamedDefaults(t *testing.T) {
	th, err := Named("monochrome")
	if err != nil || th.Accent != "#ff4b00" || th.Text != "#c7c7c7" || th.PageBg != "#181818" {
		t.Fatalf("%+v %v", th, err)
	}
	light, err := Named("monochrome-light")
	if err != nil || light.Accent != "#c43b00" || light.Text != "#242424" {
		t.Fatalf("%+v %v", light, err)
	}
	hc, err := Named("high-contrast")
	if err != nil || hc.Name != "high-contrast" || hc.PageBg != "#000000" || hc.Text != "#ffffff" || hc.Accent != "#ffff00" {
		t.Fatalf("%+v %v", hc, err)
	}
}

func TestLoadFileOverrides(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "theme.json")
	if err := os.WriteFile(p, []byte(`{"name":"custom","vars":{"accent":"#00ff00","text":"#111111"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	th, err := LoadFile(p)
	if err != nil || th.Accent != "#00ff00" || th.Text != "#111111" {
		t.Fatalf("%+v %v", th, err)
	}
}

func TestMatchesMiseMonochrome(t *testing.T) {
	home, _ := os.UserHomeDir()
	p := filepath.Join(home, "repos", "mise", "ai", "pi", "themes", "monochrome.json")
	if _, err := os.Stat(p); err != nil {
		t.Skip(err)
	}
	got, err := LoadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	want := Monochrome()
	if got.Accent != want.Accent || got.Text != want.Text || got.Surface != want.Surface || got.PageBg != want.PageBg {
		t.Fatalf("mise %+v vs bundled %+v", got, want)
	}
}
