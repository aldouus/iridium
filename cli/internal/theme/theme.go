package theme

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/lipgloss"
)

const ansiAccent lipgloss.Color = "11"

type Theme struct {
	Name            string
	Accent          lipgloss.Color
	Text            lipgloss.Color
	Muted           lipgloss.Color
	Dim             lipgloss.Color
	Border          lipgloss.Color
	BorderMuted     lipgloss.Color
	Surface         lipgloss.Color
	SurfaceRaised   lipgloss.Color
	SurfaceSelected lipgloss.Color
	PageBg          lipgloss.Color
	Plain           bool
	native          bool
}

func Default() Theme {
	return Theme{
		Name:   "default",
		Accent: ansiAccent,
		native: true,
	}
}

func Monochrome() Theme {
	return Default()
}

func Named(name string) (Theme, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "monochrome", "default", "dark", "monochrome-light", "light":
		return Default(), nil
	case "high-contrast", "highcontrast", "hc":
		return HighContrast(), nil
	default:
		return Theme{}, fmt.Errorf("unknown theme %q", name)
	}
}

func HighContrast() Theme {
	th, err := Parse(highContrastJSON)
	if err != nil {
		return Theme{
			Name:            "high-contrast",
			Accent:          "#ffff00",
			Text:            "#ffffff",
			Muted:           "#ffff00",
			Dim:             "#ffffff",
			Border:          "#ffffff",
			BorderMuted:     "#ffff00",
			Surface:         "#000000",
			SurfaceRaised:   "#000000",
			SurfaceSelected: "#0000af",
			PageBg:          "#000000",
		}
	}
	return th
}

func LoadFile(path string) (Theme, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Theme{}, err
	}
	return Parse(raw)
}

func Parse(raw []byte) (Theme, error) {
	var file struct {
		Name   string            `json:"name"`
		Vars   map[string]string `json:"vars"`
		Export map[string]string `json:"export"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return Theme{}, err
	}
	base := Theme{Name: file.Name}
	if base.Name == "" {
		base.Name = "custom"
	}
	v := file.Vars
	if v == nil {
		v = map[string]string{}
	}
	resolve := func(key string) string {
		c, ok := v[key]
		if !ok || c == "" {
			return ""
		}
		if strings.HasPrefix(c, "#") {
			return c
		}
		if next, ok := v[c]; ok && next != "" {
			return next
		}
		return c
	}
	set := func(dst *lipgloss.Color, keys ...string) {
		for _, k := range keys {
			if c := resolve(k); c != "" {
				*dst = lipgloss.Color(c)
				return
			}
		}
	}
	set(&base.Accent, "accent")
	set(&base.Text, "text")
	set(&base.Muted, "muted")
	set(&base.Dim, "dim")
	set(&base.Border, "border")
	set(&base.BorderMuted, "borderMuted")
	set(&base.Surface, "surface", "toolSurface")
	set(&base.SurfaceRaised, "surfaceRaised")
	set(&base.SurfaceSelected, "surfaceSelected")
	if file.Export != nil {
		if c := file.Export["pageBg"]; c != "" {
			base.PageBg = lipgloss.Color(c)
		}
		if c := file.Export["cardBg"]; c != "" && base.Surface == "" {
			base.Surface = lipgloss.Color(c)
		}
		if c := file.Export["infoBg"]; c != "" && base.SurfaceRaised == "" {
			base.SurfaceRaised = lipgloss.Color(c)
		}
	}
	if base.PageBg == "" {
		if base.Text != "" {
			base.PageBg = base.Text
		} else {
			base.PageBg = "#181818"
		}
	}
	return base, nil
}

func noColor() bool {
	v, ok := os.LookupEnv("NO_COLOR")
	return ok && v != ""
}

func (t Theme) Accessible() bool {
	return t.Plain || noColor()
}

func (t Theme) Styles() Styles {
	if t.Accessible() {
		return t.plainStyles()
	}
	if t.native {
		return t.terminalStyles()
	}
	return t.colorStyles()
}

func (t Theme) accent() lipgloss.Color {
	if t.Accent != "" {
		return t.Accent
	}
	return ansiAccent
}

func (t Theme) terminalStyles() Styles {
	base := lipgloss.NewStyle()
	faint := base.Faint(true)
	bold := base.Bold(true)
	return Styles{
		Text:      base,
		Muted:     faint,
		Dim:       faint,
		Accent:    base.Foreground(t.accent()),
		Title:     bold,
		Tab:       faint.Padding(0, 2),
		TabActive: bold.Underline(true).Padding(0, 2),
		Row:       base,
		RowActive: base.Reverse(true),
		Button:    base.Reverse(true).Bold(true).Padding(0, 2),
		Unread:    bold,
		Help:      faint,
		Error:     bold.Foreground(lipgloss.Color("9")),
	}
}

func (t Theme) colorStyles() Styles {
	return Styles{
		Text:      lipgloss.NewStyle().Foreground(t.Text),
		Muted:     lipgloss.NewStyle().Foreground(t.Muted),
		Dim:       lipgloss.NewStyle().Foreground(t.Dim),
		Accent:    lipgloss.NewStyle().Foreground(t.Accent),
		Title:     lipgloss.NewStyle().Foreground(t.Text).Bold(true),
		Tab:       lipgloss.NewStyle().Foreground(t.Dim).Padding(0, 2),
		TabActive: lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Underline(true).Padding(0, 2),
		Row:       lipgloss.NewStyle().Foreground(t.Text),
		RowActive: lipgloss.NewStyle().Foreground(t.Text).Background(t.SurfaceSelected),
		Button:    lipgloss.NewStyle().Foreground(t.PageBg).Background(t.Accent).Bold(true).Padding(0, 2),
		Unread:    lipgloss.NewStyle().Foreground(t.Accent),
		Help:      lipgloss.NewStyle().Foreground(t.Dim),
		Error:     lipgloss.NewStyle().Foreground(t.Accent).Bold(true),
	}
}

func (t Theme) plainStyles() Styles {
	base := lipgloss.NewStyle()
	return Styles{
		Text:      base,
		Muted:     base,
		Dim:       base,
		Accent:    base,
		Title:     base.Bold(true),
		Tab:       base.Padding(0, 2),
		TabActive: base.Bold(true).Underline(true).Padding(0, 2),
		Row:       base,
		RowActive: base.Bold(true),
		Button:    base.Bold(true).Underline(true),
		Unread:    base.Bold(true),
		Help:      base,
		Error:     base.Bold(true),
	}
}

func (t Theme) ApplyTextarea(ta *textarea.Model) {
	none := lipgloss.NewStyle()
	if t.Accessible() {
		ta.Prompt = "  "
		empty := textarea.Style{
			Base:             none,
			CursorLine:       none,
			CursorLineNumber: none,
			EndOfBuffer:      none,
			LineNumber:       none,
			Placeholder:      none,
			Prompt:           none,
			Text:             none,
		}
		ta.FocusedStyle = empty
		ta.BlurredStyle = empty
		ta.Cursor.Style = none
		ta.Cursor.TextStyle = none
		ta.Blur()
		return
	}
	if t.native {
		faint := none.Faint(true)
		clean := textarea.Style{
			Base:             none,
			CursorLine:       none,
			CursorLineNumber: none,
			EndOfBuffer:      none,
			LineNumber:       none,
			Placeholder:      faint,
			Prompt:           none,
			Text:             none,
		}
		ta.FocusedStyle = clean
		ta.BlurredStyle = clean
		ta.Cursor.Style = none
		ta.Cursor.TextStyle = none
		ta.Blur()
		return
	}
	fg := func(c lipgloss.Color) lipgloss.Style {
		if c == "" {
			return none
		}
		return lipgloss.NewStyle().Foreground(c)
	}
	cursorLine := none
	if t.SurfaceSelected != "" {
		cursorLine = lipgloss.NewStyle().Background(t.SurfaceSelected)
	}
	focused := textarea.Style{
		Base:             none,
		CursorLine:       cursorLine,
		CursorLineNumber: fg(t.Dim),
		EndOfBuffer:      fg(t.Dim),
		LineNumber:       fg(t.Dim),
		Placeholder:      fg(t.Muted),
		Prompt:           fg(t.Accent),
		Text:             fg(t.Text),
	}
	blurred := focused
	blurred.CursorLine = none
	ta.FocusedStyle = focused
	ta.BlurredStyle = blurred
	ta.Cursor.Style = none
	ta.Cursor.TextStyle = none
	ta.Blur()
}

type Styles struct {
	Text, Muted, Dim, Accent, Title lipgloss.Style
	Tab, TabActive                  lipgloss.Style
	Row, RowActive                  lipgloss.Style
	Button                          lipgloss.Style
	Unread, Help, Error             lipgloss.Style
}
