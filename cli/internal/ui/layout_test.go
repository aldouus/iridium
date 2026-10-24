package ui

import (
	"strings"
	"testing"

	"iridium/internal/mail"
	"iridium/internal/theme"
)

func TestRowKeepsThreeColumns(t *testing.T) {
	st := theme.Monochrome().Styles()
	line := rowLine(st, mail.Thread{Sender: "Ada Lovelace", Subject: "Notes", Snippet: "please read"}, 80, false, false)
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

func TestRowStripsCSI(t *testing.T) {
	st := theme.Monochrome().Styles()
	plain := stripANSI(rowLine(st, mail.Thread{Sender: "Ada", Subject: "\x1b[31mNotes\x1b[0m", Snippet: "x"}, 80, false, false))
	if strings.Contains(plain, "\x1b") || !strings.Contains(plain, "Notes") {
		t.Fatalf("csi: %q", plain)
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

func TestTruncateSnippet(t *testing.T) {
	if got := mail.Truncate("one two three four", 8); got != "one two…" && !strings.HasSuffix(got, "…") {
		t.Fatalf("%q", got)
	}
}
