package ui

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	"iridium/internal/mail"
	"iridium/internal/theme"
)

func rowLine(th theme.Styles, t mail.Thread, width int, active bool) string {
	if width < 1 {
		width = 1
	}
	st := th.Row
	if active {
		st = th.RowActive
	} else if t.Unread {
		st = th.Unread
	}
	inner := width - st.GetHorizontalPadding()
	if inner < 1 {
		inner = 1
	}
	senderW, subjW, snipW := rowColumns(inner)
	sender := pad(mail.Truncate(displaySender(t.Sender), senderW), senderW)
	subj := pad(mail.Truncate(t.Subject, subjW), subjW)
	snip := pad(mail.Truncate(t.Snippet, snipW), snipW)
	line := sender + "  " + subj + "  " + snip
	if utf8.RuneCountInString(line) > inner {
		line = string([]rune(line)[:inner])
	}
	return st.Width(width).MaxWidth(width).Render(line)
}

func clipCols(s string, n int) string {
	if n < 1 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func rowColumns(inner int) (senderW, subjW, snipW int) {
	if inner < 4 {
		inner = 4
	}
	senderW = inner * 22 / 100
	subjW = inner * 38 / 100
	if senderW < 1 {
		senderW = 1
	}
	if subjW < 1 {
		subjW = 1
	}
	snipW = inner - senderW - subjW - 4
	for snipW < 1 && (subjW > 1 || senderW > 1) {
		if subjW >= senderW && subjW > 1 {
			subjW--
		} else if senderW > 1 {
			senderW--
		}
		snipW = inner - senderW - subjW - 4
	}
	if snipW < 0 {
		snipW = 0
	}
	return senderW, subjW, snipW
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

func center(s string, width, height int) string {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, s)
}
