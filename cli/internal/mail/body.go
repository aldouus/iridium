package mail

import (
	"html"
	"strings"
	"unicode"
	"unicode/utf8"
)

func (m Message) Normalized() Message {
	raw := m.Body
	if m.HTML {
		raw = htmlText(m.Body)
		m.HTML = false
	}
	if strings.TrimSpace(m.Quote) == "" {
		m.Body, m.Quote = splitQuote(raw)
	} else {
		m.Body = strings.TrimSpace(raw)
	}
	return m
}

func splitQuote(s string) (body, quote string) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	cut := -1
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, ">") {
			if i > 0 && wroteLine(lines[i-1]) {
				cut = i - 1
			} else {
				cut = i
			}
			break
		}
		if wroteLine(line) {
			cut = i
			break
		}
	}
	if cut < 0 {
		return strings.TrimSpace(s), ""
	}
	return strings.TrimSpace(strings.Join(lines[:cut], "\n")), strings.TrimSpace(strings.Join(lines[cut:], "\n"))
}

func wroteLine(s string) bool {
	s = strings.TrimSpace(strings.ToLower(s))
	if !strings.HasPrefix(s, "on ") {
		return false
	}
	return strings.Contains(s, "wrote:") || strings.HasSuffix(s, "wrote")
}

func htmlText(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	var b strings.Builder
	i := 0
	skip := ""
	nl := true
	space := false
	for i < len(s) {
		if skip != "" {
			end := strings.Index(strings.ToLower(s[i:]), skip)
			if end < 0 {
				break
			}
			i += end + len(skip)
			skip = ""
			continue
		}
		if s[i] == '<' {
			j := strings.IndexByte(s[i:], '>')
			if j < 0 {
				break
			}
			tag := s[i+1 : i+j]
			i += j + 1
			name, close := tagName(tag)
			switch name {
			case "script", "style":
				if !close {
					skip = "</" + name + ">"
				}
			case "br":
				b.WriteByte('\n')
				nl, space = true, false
			case "p":
				if close && b.Len() > 0 {
					b.WriteString("\n\n")
					nl, space = true, false
				}
			case "div", "tr", "table", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "pre":
				if b.Len() > 0 && !nl {
					b.WriteByte('\n')
					nl = true
				}
				space = false
			case "li":
				if !close {
					if !nl {
						b.WriteByte('\n')
					}
					b.WriteString("- ")
					nl, space = false, false
				} else if !nl {
					b.WriteByte('\n')
					nl = true
				}
			}
			continue
		}
		if s[i] == '&' {
			ent, n := readEntity(s[i:])
			i += n
			for _, r := range ent {
				if unicode.IsSpace(r) {
					if !nl && !space {
						b.WriteByte(' ')
						space = true
					}
					continue
				}
				b.WriteRune(r)
				nl, space = false, false
			}
			continue
		}
		r, w := utf8.DecodeRuneInString(s[i:])
		i += w
		if unicode.IsSpace(r) {
			if !nl && !space {
				b.WriteByte(' ')
				space = true
			}
			continue
		}
		b.WriteRune(r)
		nl, space = false, false
	}
	return strings.TrimSpace(b.String())
}

func tagName(tag string) (name string, close bool) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return "", false
	}
	if tag[0] == '/' {
		close = true
		tag = tag[1:]
	}
	for i, r := range tag {
		if r == ' ' || r == '\t' || r == '\n' || r == '/' {
			tag = tag[:i]
			break
		}
	}
	return strings.ToLower(tag), close
}

func readEntity(s string) (string, int) {
	if len(s) < 3 || s[0] != '&' {
		return "&", 1
	}
	end := strings.IndexByte(s, ';')
	if end < 0 || end > 12 {
		return "&", 1
	}
	return html.UnescapeString(s[:end+1]), end + 1
}
