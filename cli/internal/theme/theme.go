package theme

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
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
			SurfaceSelected: "#e9e9e9",
			PageBg:          "#f7f7f7",
		}
	}
	return th
}

func MonochromeAccent() Theme {
	th, err := Parse(monochromeAccentJSON)
	if err != nil {
		return Theme{
			Name:            "monochrome-accent",
			Accent:          "#ff4b00",
			Text:            "#c7c7c7",
			Muted:           "#9a9a9a",
			Dim:             "#707070",
			Border:          "#858585",
			BorderMuted:     "#4d4d4d",
			Surface:         "#202020",
			SurfaceRaised:   "#2a2a2a",
			SurfaceSelected: "#f4f4f4",
			PageBg:          "#181818",
		}
	}
	return th
}

func Named(name string) (Theme, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "monochrome", "default", "dark":
		return Monochrome(), nil
	case "monochrome-accent", "accent":
		return MonochromeAccent(), nil
	case "monochrome-light", "light":
		return MonochromeLight(), nil
	default:
		return Theme{}, fmt.Errorf("unknown theme %q", name)
	}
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

func (t Theme) Styles() Styles {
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
		RowActive: lipgloss.NewStyle().Foreground(selectedInk(t)).Background(t.SurfaceSelected),
		Button:    lipgloss.NewStyle().Foreground(t.PageBg).Background(t.Accent).Bold(true).Padding(0, 2),
		ButtonIdle: lipgloss.NewStyle().Foreground(t.Accent).Border(lipgloss.NormalBorder()).
			BorderForeground(t.Accent).Padding(0, 2),
		Unread: lipgloss.NewStyle().Foreground(t.Accent),
		Help:   lipgloss.NewStyle().Foreground(t.Dim),
	}
}

func selectedInk(t Theme) lipgloss.Color {
	if lightHex(string(t.SurfaceSelected)) {
		return "#1a1a1a"
	}
	return t.Text
}

func Light(c lipgloss.Color) bool {
	return lightHex(string(c))
}

func lightHex(s string) bool {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return false
	}
	n, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return false
	}
	r := int((n >> 16) & 0xff)
	g := int((n >> 8) & 0xff)
	b := int(n & 0xff)
	return r+g+b >= 520
}

type Styles struct {
	Text, Muted, Dim, Accent, Title lipgloss.Style
	Tab, TabActive                  lipgloss.Style
	Row, RowActive                  lipgloss.Style
	Button, ButtonIdle              lipgloss.Style
	Unread, Help                    lipgloss.Style
}
