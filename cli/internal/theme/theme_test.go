package theme

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNamedDefaults(t *testing.T) {
	th, err := Named("monochrome")
	if err != nil || !th.native || th.Name != "default" || th.Accent != ansiAccent || th.Text != "" || th.PageBg != "" {
		t.Fatalf("%+v %v", th, err)
	}
	light, err := Named("monochrome-light")
	if err != nil || !light.native || light.Accent != th.Accent {
		t.Fatalf("%+v %v", light, err)
	}
}

func TestLoadFileOverrides(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "theme.json")
	if err := os.WriteFile(p, []byte(`{"name":"custom","vars":{"accent":"#00ff00","text":"#111111"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	th, err := LoadFile(p)
	if err != nil || th.Accent != "#00ff00" || th.Text != "#111111" || th.PageBg != "#111111" || th.native {
		t.Fatalf("%+v %v", th, err)
	}
}
