package mail

import (
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Sanitizer strips terminal control data from mail text after HTML entity decoding.
type Sanitizer struct{}

func (Sanitizer) String(s string) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == 0x1b:
			i = skipESC(s, i)
		case c == 0x9b:
			i = skipCSI(s, i+1)
		case c == 0x9d:
			i = skipOSC(s, i+1)
		case c == 0x90 || c == 0x98 || c == 0x9e || c == 0x9f:
			i = skipST(s, i+1)
		case c < 0x20 && c != '\n' && c != '\t':
			i++
		case c >= 0x80 && c <= 0x9f:
			i++
		default:
			r, w := utf8.DecodeRuneInString(s[i:])
			if r == utf8.RuneError && w == 1 {
				i++
				continue
			}
			b.WriteRune(r)
			i += w
		}
	}
	return b.String()
}

func (s Sanitizer) Filename(in string) string {
	in = s.String(in)
	in = strings.ReplaceAll(in, "\\", "/")
	in = filepath.Base(in)
	var b strings.Builder
	for _, r := range in {
		if filenameRune(r) {
			b.WriteRune(r)
		}
	}
	name := b.String()
	if name == "" || name == "." || name == ".." {
		return "attachment"
	}
	return name
}

func filenameRune(r rune) bool {
	return r == '.' || r == '_' || r == '-' ||
		(r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
}

func skipESC(s string, i int) int {
	i++
	if i >= len(s) {
		return i
	}
	switch s[i] {
	case '[':
		return skipCSI(s, i+1)
	case ']':
		return skipOSC(s, i+1)
	case 'P', 'X', '^', '_':
		return skipST(s, i+1)
	default:
		return i + 1
	}
}

func skipCSI(s string, i int) int {
	for i < len(s) {
		c := s[i]
		i++
		if c >= 0x40 && c <= 0x7e {
			return i
		}
	}
	return i
}

func skipOSC(s string, i int) int {
	for i < len(s) {
		c := s[i]
		if c == 0x07 {
			return i + 1
		}
		if c == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
			return i + 2
		}
		i++
	}
	return i
}

func skipST(s string, i int) int {
	for i < len(s) {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
			return i + 2
		}
		if s[i] == 0x9c {
			return i + 1
		}
		i++
	}
	return i
}
