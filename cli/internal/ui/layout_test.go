package ui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"iridium/internal/mail"
	"iridium/internal/theme"
)

func TestRowKeepsThreeColumns(t *testing.T) {
	st := theme.Monochrome().Styles()
	line := rowLine(st, mail.Thread{Sender: "Ada Lovelace", Subject: "Notes", Snippet: "please read"}, 80, false)
	if !strings.Contains(line, "Ada") || !strings.Contains(line, "Notes") || !strings.Contains(line, "please") {
		t.Fatalf("%q", line)
	}
	plain := stripANSI(line)
	ada := strings.Index(plain, "Ada")
	notes := strings.Index(plain, "Notes")
	please := strings.Index(plain, "please")
	if ada < 0 || notes <= ada || please <= notes {
		t.Fatalf("columns not spaced: %q", plain)
	}
	if notes-ada < 12 || please-notes < 8 {
		t.Fatalf("columns too tight: %q", plain)
	}
}

func stripANSI(s string) string {
	var b strings.Builder
	skip := false
	for _, r := range s {
		if r == 0x1b {
			skip = true
			continue
		}
		if skip {
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				skip = false
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func TestSelectedRowStaysOneLine(t *testing.T) {
	st := theme.MonochromeLight().Styles()
	th := mail.Thread{Sender: "Ada Lovelace", Subject: "Notes on the engine", Snippet: "please read this carefully today", Unread: true}
	for _, w := range []int{80, 120} {
		for _, active := range []bool{false, true} {
			line := rowLine(st, th, w, active)
			if strings.Contains(line, "\n") {
				t.Fatalf("w=%d active=%v wrapped: %q", w, active, stripANSI(line))
			}
		}
	}
	plainOff := stripANSI(rowLine(st, th, 80, false))
	plainOn := stripANSI(rowLine(st, th, 80, true))
	if utf8.RuneCountInString(plainOff) != utf8.RuneCountInString(plainOn) || utf8.RuneCountInString(plainOn) != 80 {
		t.Fatalf("off %d on %d\nOFF %q\nON  %q", utf8.RuneCountInString(plainOff), utf8.RuneCountInString(plainOn), plainOff, plainOn)
	}
}

func TestLetterPageCapsAtSheet(t *testing.T) {
	full := letterPage(200, 80)
	if full.width != letterCols || full.height != letterRows {
		t.Fatalf("full %+v", full)
	}
	small := letterPage(80, 24)
	if small.width >= 80 || small.height >= 23 {
		t.Fatalf("should fit inside the terminal: %+v", small)
	}
	if small.width*letterRows < small.height*letterCols-letterCols {
		t.Fatalf("too narrow for a letter: %+v", small)
	}
}

func TestTruncateSnippet(t *testing.T) {
	if got := mail.Truncate("one two three four", 8); got != "one two…" && !strings.HasSuffix(got, "…") {
		t.Fatalf("%q", got)
	}
}
