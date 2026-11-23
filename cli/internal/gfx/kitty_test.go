package gfx

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi/kitty"
)

func TestKittyBlockPlaceholders(t *testing.T) {
	Reset()
	raw := onePixelPNG(t)
	got, ok := Block(raw, 20, 8, false)
	if ok || got != "" {
		t.Fatalf("disabled: %q %v", got, ok)
	}
	got, ok = Block(raw, 20, 8, true)
	if !ok || !strings.Contains(got, "\x1b_G") || !strings.Contains(got, "U=1") || !strings.Contains(got, string(kitty.Placeholder)) {
		t.Fatalf("first %v %q", ok, got)
	}
	again, ok := Block(raw, 20, 8, true)
	if !ok || strings.Contains(again, "\x1b_G") || !strings.Contains(again, string(kitty.Placeholder)) {
		t.Fatalf("second should not retransmit: %q", again)
	}
}

func onePixelPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
