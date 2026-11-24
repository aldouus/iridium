package ui

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	"iridium/internal/mail"
	"iridium/internal/theme"
)

func rowLine(th theme.Styles, t mail.Thread, width int, active bool) string {
	if width < 20 {
		width = 20
	}
	st := th.Row
	if active {
		st = th.RowActive
	} else if t.Unread {
		st = th.Unread
	}
	inner := width
	senderW := max(8, inner*22/100)
	subjW := max(8, inner*38/100)
	snipW := inner - senderW - subjW - 4
	if snipW < 1 {
		snipW = 1
		senderW = max(4, inner/5)
		subjW = max(4, inner-senderW-snipW-4)
	}
	sender := pad(mail.Truncate(displaySender(t.Sender), senderW), senderW)
	subj := pad(mail.Truncate(t.Subject, subjW), subjW)
	snip := pad(mail.Truncate(t.Snippet, snipW), snipW)
	line := pad(sender+"  "+subj+"  "+snip, inner)
	return st.Width(width).MaxHeight(1).Render(line)
}

func displaySender(from string) string {
	from = strings.TrimSpace(from)
	if i := strings.Index(from, "<"); i > 0 {
		return strings.Trim(from[:i], `"' `)
	}
	return from
}

func pad(s string, w int) string {
	n := utf8.RuneCountInString(s)
	if n >= w {
		return s
	}
	return s + strings.Repeat(" ", w-n)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// US Letter at 10 characters per inch and 6 lines per inch.
const (
	letterCols = 85
	letterRows = 66
)

type pageBox struct {
	width   int
	height  int
	marginX int
	marginY int
}

func (p pageBox) textWidth() int {
	w := p.width - 2*p.marginX
	if w < 8 {
		return 8
	}
	return w
}

// letterPage is the largest US Letter sheet that fits in the terminal, capped
// at 85×66. termH includes the footer row reserved below the page.
func letterPage(termW, termH int) pageBox {
	if termW < 1 {
		termW = 1
	}
	if termH < 2 {
		termH = 2
	}
	innerW := termW - 2
	innerH := termH - 1 - 2
	if innerW < 12 {
		innerW = 12
	}
	if innerH < 6 {
		innerH = 6
	}
	w, h := letterCols, letterRows
	if w > innerW || h > innerH {
		sW := innerW * 1000 / letterCols
		sH := innerH * 1000 / letterRows
		s := sW
		if sH < s {
			s = sH
		}
		w = letterCols * s / 1000
		h = letterRows * s / 1000
		if w < 12 {
			w = min(12, innerW)
		}
		if h < 6 {
			h = min(6, innerH)
		}
		if w > innerW {
			w = innerW
		}
		if h > innerH {
			h = innerH
		}
	}
	mx := w * 10 / letterCols
	my := h * 6 / letterRows
	if w-2*mx < 8 {
		mx = max(0, (w-8)/2)
	}
	if h-2*my < 4 {
		my = max(0, (h-4)/2)
	}
	return pageBox{width: w, height: h, marginX: mx, marginY: my}
}

func frameTextWidth(termW int) int {
	// Two columns for the border and two for a dim gutter on each side, when
	// the window has room. The letter grows and shrinks with the terminal,
	// capped at a US Letter line.
	room := termW - 6
	if room > letterCols {
		room = letterCols
	}
	if room < 8 {
		room = max(1, termW-2)
	}
	return room
}

func visibleWidth(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			if i+1 < len(s) && s[i+1] == ']' {
				i += 2
				for i < len(s) {
					if s[i] == 0x07 {
						i++
						break
					}
					if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
						i += 2
						break
					}
					i++
				}
				continue
			}
			i++
			for i < len(s) {
				c := s[i]
				i++
				if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
					break
				}
			}
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
		n++
	}
	return n
}

func padVisible(s string, w int) string {
	n := visibleWidth(s)
	if n >= w {
		return s
	}
	return s + strings.Repeat(" ", w-n)
}

func clipRunes(s string, n int) string {
	r := []rune(s)
	if n <= 0 || len(r) <= n {
		if n <= 0 {
			return ""
		}
		return s
	}
	if n == 1 {
		return "…"
	}
	return string(r[:n-1]) + "…"
}

func (m Model) layoutThreadViewport() Model {
	m.vp.Width = max(1, m.width)
	m.vp.Height = max(1, m.height-1)
	m.vp.SetContent(m.threadDocument())
	return m
}

func center(s string, width, height int) string {
	return place(s, width, height, lipgloss.Center, lipgloss.Center)
}

func placeTop(s string, width, height int) string {
	return place(s, width, height, lipgloss.Center, lipgloss.Top)
}

func place(s string, width, height int, h lipgloss.Position, v lipgloss.Position) string {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	return lipgloss.Place(width, height, h, v, s)
}

func (m Model) layoutCompose() Model {
	page := letterPage(m.width, m.height)
	m.compose.SetWidth(page.textWidth())
	h := page.height - 2*page.marginY - 8
	if h < 4 {
		h = 4
	}
	m.compose.SetHeight(h)
	return m
}
