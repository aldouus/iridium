package gfx

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strings"
	"sync"

	"github.com/charmbracelet/x/ansi/kitty"
)

// Available reports whether the terminal is likely to honor the Kitty graphics
// protocol. IRIDIUM_KITTY=1 forces it on; IRIDIUM_KITTY=0 forces it off.
func Available() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("IRIDIUM_KITTY"))) {
	case "1", "true", "yes":
		return true
	case "0", "false", "no":
		return false
	}
	if os.Getenv("KITTY_WINDOW_ID") != "" || strings.Contains(os.Getenv("TERM"), "kitty") {
		return true
	}
	if os.Getenv("GHOSTTY_RESOURCES_DIR") != "" || os.Getenv("TERM_PROGRAM") == "ghostty" {
		return true
	}
	if os.Getenv("WEZTERM_EXECUTABLE") != "" || os.Getenv("TERM_PROGRAM") == "WezTerm" {
		return true
	}
	return false
}

var sent sync.Map

// Reset clears the set of images already transmitted. Tests use this.
func Reset() { sent = sync.Map{} }

// Block renders PNG, JPEG, or GIF bytes as Kitty unicode placeholders.
// The image is transmitted once per process; later calls only emit placeholders
// so a full-screen redraw does not resend the payload. ok is false when Kitty
// is disabled or the bytes are not a decodable image.
func Block(data []byte, maxCols, maxRows int, enable bool) (string, bool) {
	if !enable || len(data) == 0 || maxCols < 1 || maxRows < 1 {
		return "", false
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", false
	}
	b := img.Bounds()
	cols, rows := fit(b.Dx(), b.Dy(), maxCols, maxRows)
	id := imageID(data)
	ph := placeholders(id, cols, rows)
	if _, loaded := sent.LoadOrStore(id, true); loaded {
		return ph, true
	}
	var buf bytes.Buffer
	err = kitty.EncodeGraphics(&buf, img, &kitty.Options{
		Action:           kitty.TransmitAndPut,
		Quite:            2,
		ID:               int(id),
		Format:           kitty.PNG,
		Transmission:     kitty.Direct,
		VirtualPlacement: true,
		Columns:          cols,
		Rows:             rows,
		Chunk:            true,
	})
	if err != nil {
		sent.Delete(id)
		return "", false
	}
	return buf.String() + ph, true
}

func imageID(data []byte) uint32 {
	h := fnv.New32a()
	_, _ = h.Write(data)
	id := h.Sum32() & 0x7fffffff
	if id == 0 {
		id = 1
	}
	return id
}

func fit(pxW, pxH, maxCols, maxRows int) (cols, rows int) {
	const cellW, cellH = 8, 16
	if pxW < 1 {
		pxW = 1
	}
	if pxH < 1 {
		pxH = 1
	}
	cols = (pxW + cellW - 1) / cellW
	rows = (pxH + cellH - 1) / cellH
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	if cols > maxCols {
		rows = rows * maxCols / cols
		cols = maxCols
	}
	if rows > maxRows {
		cols = cols * maxRows / rows
		rows = maxRows
	}
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	if cols > 200 {
		cols = 200
	}
	if rows > 200 {
		rows = 200
	}
	return cols, rows
}

func placeholders(id uint32, cols, rows int) string {
	r := byte(id >> 16)
	g := byte(id >> 8)
	b := byte(id)
	hi := int((id >> 24) & 0xff)
	var bld strings.Builder
	for row := 0; row < rows; row++ {
		fmt.Fprintf(&bld, "\x1b[38;2;%d;%d;%dm", r, g, b)
		for col := 0; col < cols; col++ {
			bld.WriteRune(kitty.Placeholder)
			bld.WriteRune(kitty.Diacritic(row))
			bld.WriteRune(kitty.Diacritic(col))
			if hi != 0 {
				bld.WriteRune(kitty.Diacritic(hi))
			}
		}
		bld.WriteString("\x1b[39m")
		if row+1 < rows {
			bld.WriteByte('\n')
		}
	}
	return bld.String()
}
