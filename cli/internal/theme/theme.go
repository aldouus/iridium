package theme

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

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
}

func Monochrome() Theme {
	th, err := Parse(monochromeJSON)
	if err != nil {
		return Theme{
			Name:            "monochrome",
			Accent:          "#ff4b00",
			Text:            "#c7c7c7",
			Muted:           "#9a9a9a",
			Dim:             "#707070",
			Border:          "#858585",
			BorderMuted:     "#4d4d4d",
			Surface:         "#202020",
			SurfaceRaised:   "#2a2a2a",
			SurfaceSelected: "#383838",
			PageBg:          "#181818",
		}
	}
	return th
}

func MonochromeLight() Theme {
	th, err := Parse(monochromeLightJSON)
	if err != nil {
		return Theme{
			Name:            "monochrome-light",
			Accent:          "#c43b00",
			Text:            "#242424",
			Muted:           "#525252",
			Dim:             "#707070",
			Border:          "#666666",
			BorderMuted:     "#a0a0a0",
			Surface:         "#f3f3f3",
			SurfaceRaised:   "#e8e8e8",
			SurfaceSelected: "#c4c4c4",
			PageBg:          "#f7f7f7",
		}
	}
	return th
}

func Named(name string) (Theme, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "monochrome", "default", "dark":
		return Monochrome(), nil
	case "monochrome-light", "light":
		return MonochromeLight(), nil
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
		base.PageBg = "#181818"
	}
	if base.Surface == "" && file.Export != nil && file.Export["cardBg"] != "" {
		base.Surface = lipgloss.Color(file.Export["cardBg"])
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
	return t.colorStyles()
}

func (t Theme) colorStyles() Styles {
	return Styles{
		Text:   lipgloss.NewStyle().Foreground(t.Text),
		Muted:  lipgloss.NewStyle().Foreground(t.Muted),
		Dim:    lipgloss.NewStyle().Foreground(t.Dim),
		Accent: lipgloss.NewStyle().Foreground(t.Accent),
		Title:  lipgloss.NewStyle().Foreground(t.Text).Bold(true),
		Tab:    lipgloss.NewStyle().Foreground(t.Dim).Padding(0, 2),
		TabActive: lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Padding(0, 2).
			BorderBottom(true).BorderForeground(t.Accent),
		Row:       lipgloss.NewStyle().Foreground(t.Text),
		RowActive: lipgloss.NewStyle().Foreground(t.Text).Background(t.SurfaceSelected),
		Button:    lipgloss.NewStyle().Foreground(t.PageBg).Background(t.Accent).Bold(true).Padding(0, 2),
		ButtonIdle: lipgloss.NewStyle().Foreground(t.Accent).Border(lipgloss.NormalBorder()).
			BorderForeground(t.Accent).Padding(0, 2),
		Unread: lipgloss.NewStyle().Foreground(t.Accent),
		Help:   lipgloss.NewStyle().Foreground(t.Dim),
	}
}

func (t Theme) plainStyles() Styles {
	base := lipgloss.NewStyle()
	return Styles{
		Text:       base,
		Muted:      base,
		Dim:        base,
		Accent:     base,
		Title:      base.Bold(true),
		Tab:        base.Padding(0, 2),
		TabActive:  base.Bold(true).Underline(true).Padding(0, 2),
		Row:        base,
		RowActive:  base.Bold(true),
		Button:     base.Bold(true).Underline(true),
		ButtonIdle: base,
		Unread:     base.Bold(true),
		Help:       base,
	}
}

type Styles struct {
	Text, Muted, Dim, Accent, Title lipgloss.Style
	Tab, TabActive                  lipgloss.Style
	Row, RowActive                  lipgloss.Style
	Button, ButtonIdle              lipgloss.Style
	Unread, Help                    lipgloss.Style
}
