package clipimg

import (
	"bytes"
	"context"
	"encoding/base64"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Read returns an image from the system clipboard, as PNG when the OS can
// convert it. ok is false when the clipboard has no image or the tool is missing.
func Read() (data []byte, mimeType string, ok bool) {
	switch runtime.GOOS {
	case "darwin":
		return readDarwin()
	case "linux":
		return readLinux()
	case "windows":
		return readWindows()
	default:
		return nil, "", false
	}
}

func readDarwin() ([]byte, string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "osascript", "-l", "JavaScript", "-e", darwinJS)
	out, err := cmd.Output()
	if err != nil {
		return nil, "", false
	}
	s := strings.TrimSpace(string(out))
	if s == "" {
		return nil, "", false
	}
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(raw) == 0 {
		return nil, "", false
	}
	return raw, "image/png", true
}

const darwinJS = `
ObjC.import("AppKit");
function run() {
  var pb = $.NSPasteboard.generalPasteboard;
  var imgs = pb.readObjectsForClasses_options([$.NSImage], null);
  if (!imgs || imgs.isNil() || imgs.count === 0) return "";
  var img = imgs.objectAtIndex(0);
  var tiff = img.TIFFRepresentation;
  if (!tiff || tiff.isNil()) return "";
  var rep = $.NSBitmapImageRep.imageRepWithData(tiff);
  if (!rep || rep.isNil()) return "";
  var png = rep.representationUsingType_properties($.NSBitmapImageFileTypePNG, null);
  if (!png || png.isNil()) return "";
  return ObjC.unwrap(png.base64EncodedStringWithOptions(0));
}
`

func readLinux() ([]byte, string, bool) {
	if b, ok := run("wl-paste", "--no-newline", "--type", "image/png"); ok {
		return b, "image/png", true
	}
	if b, ok := run("xclip", "-selection", "clipboard", "-t", "image/png", "-o"); ok {
		return b, "image/png", true
	}
	return nil, "", false
}

func readWindows() ([]byte, string, bool) {
	script := `Add-Type -AssemblyName System.Windows.Forms; Add-Type -AssemblyName System.Drawing; $img = [System.Windows.Forms.Clipboard]::GetImage(); if ($img -eq $null) { exit 1 }; $ms = New-Object System.IO.MemoryStream; $img.Save($ms, [System.Drawing.Imaging.ImageFormat]::Png); [Convert]::ToBase64String($ms.ToArray())`
	b, ok := run("powershell", "-NoProfile", "-Command", script)
	if !ok {
		return nil, "", false
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(raw) == 0 {
		return nil, "", false
	}
	return raw, "image/png", true
}

func run(name string, args ...string) ([]byte, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, false
	}
	out := stdout.Bytes()
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}
