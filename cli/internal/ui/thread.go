package ui

import (
	"strings"
	"time"

	netmail "net/mail"

	"github.com/charmbracelet/lipgloss"

	"iridium/internal/mail"
)

const (
	maxColumn = 72
	cardGap   = 1
)

type threadView struct {
	msgs   []mail.Message
	sel    int
	inner  int
	width  int
	height int
}

type threadCard struct {
	lines  []string
	height int
}

func newThreadView(t mail.Thread) threadView {
	msgs := append([]mail.Message(nil), t.Messages...)
	if len(msgs) == 0 {
		n := mail.Message{From: t.Sender, To: t.To, Cc: t.Cc, Body: stripRepeatedHeader(t)}.Normalized()
		msgs = []mail.Message{n}
	}
	n := len(msgs)
	return threadView{
		msgs: msgs,
		sel:  max(0, n-1),
	}
}

func stripRepeatedHeader(t mail.Thread) string {
	lines := strings.Split(t.Body, "\n")
	i := 0
	if i < len(lines) && lines[i] == t.Sender {
		i++
	}
	if i < len(lines) && lines[i] == t.Subject {
		i++
	}
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	return strings.Join(lines[i:], "\n")
}

func (v *threadView) SetSize(width, height int) {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	v.width = width
	v.height = height
	v.clampInner()
}

func (v threadView) columnWidth() int {
	w := v.width
	if w > maxColumn {
		w = maxColumn
	}
	if w < 1 {
		return 1
	}
	return w
}

func (v threadView) columnPad() int {
	pad := (v.width - v.columnWidth()) / 2
	if pad < 0 {
		return 0
	}
	return pad
}

func (v *threadView) next() bool {
	if v.sel < len(v.msgs)-1 {
		v.sel++
		v.inner = 0
		v.clampInner()
		return true
	}
	return false
}

func (v *threadView) prev() bool {
	if v.sel > 0 {
		v.sel--
		v.inner = 0
		v.clampInner()
		return true
	}
	return false
}

func (v *threadView) selectFirst() {
	v.sel = 0
	v.inner = 0
	v.clampInner()
}

func (v *threadView) selectLast() {
	if n := len(v.msgs); n > 0 {
		v.sel = n - 1
	}
	v.inner = 0
	v.clampInner()
}

func (v *threadView) scrollInner(delta int) {
	v.inner += delta
	v.clampInner()
}

func (v *threadView) clampInner() {
	cards := v.cards()
	if v.sel < 0 || v.sel >= len(cards) {
		v.inner = 0
		return
	}
	maxInner := cards[v.sel].height - v.height
	if maxInner < 0 {
		v.inner = 0
		return
	}
	if v.inner < 0 {
		v.inner = 0
	}
	if v.inner > maxInner {
		v.inner = maxInner
	}
}

func (v threadView) selected() mail.Message {
	if v.sel < 0 || v.sel >= len(v.msgs) {
		return mail.Message{}
	}
	return v.msgs[v.sel]
}

func (v threadView) attachment() (mail.Attachment, bool) {
	if v.sel < 0 || v.sel >= len(v.msgs) {
		return mail.Attachment{}, false
	}
	for _, a := range v.msgs[v.sel].Attachments {
		if len(a.Data) > 0 || a.AttachmentID != "" {
			return a, true
		}
	}
	return mail.Attachment{}, false
}

func (v threadView) cards() []threadCard {
	col := v.columnWidth()
	out := make([]threadCard, 0, len(v.msgs))
	ink := termInk{}
	for i, msg := range v.msgs {
		out = append(out, cardRenderer{width: col, selected: i == v.sel, ink: ink}.render(msg))
	}
	return out
}

func (v threadView) stack() (lines []string, tops []int, total int) {
	cards := v.cards()
	y := 0
	for i, c := range cards {
		tops = append(tops, y)
		lines = append(lines, append([]string(nil), c.lines...)...)
		y += c.height
		if i < len(cards)-1 {
			for g := 0; g < cardGap; g++ {
				lines = append(lines, "")
				y++
			}
		}
	}
	return lines, tops, y
}

func (v threadView) offset() int {
	cards := v.cards()
	if len(cards) == 0 {
		return 0
	}
	_, tops, total := v.stack()
	i := v.sel
	if i < 0 {
		i = 0
	}
	if i >= len(cards) {
		i = len(cards) - 1
	}
	cardH := cards[i].height
	viewH := v.height
	if cardH > viewH {
		return tops[i] + v.inner
	}
	desired := tops[i] + cardH/2 - viewH/2
	maxOff := total - viewH
	if maxOff < 0 {
		maxOff = 0
	}
	if desired < 0 {
		desired = 0
	}
	if desired > maxOff {
		desired = maxOff
	}
	return desired
}

func (v threadView) View() string {
	lines, _, _ := v.stack()
	start := v.offset()
	if start < 0 {
		start = 0
	}
	end := start + v.height
	if start > len(lines) {
		start = len(lines)
	}
	if end > len(lines) {
		end = len(lines)
	}
	visible := append([]string(nil), lines[start:end]...)
	for len(visible) < v.height {
		visible = append(visible, "")
	}
	if v.height >= 0 && len(visible) > v.height {
		visible = visible[:v.height]
	}
	pad := strings.Repeat(" ", v.columnPad())
	for i, ln := range visible {
		visible[i] = pad + ln
	}
	return strings.Join(visible, "\n")
}

func (v threadView) headerLines(subject, context string, lines int) string {
	if lines <= 0 {
		return ""
	}
	ink := termInk{}
	col := v.columnWidth()
	m := cellMeasure{}
	pad := strings.Repeat(" ", v.columnPad())
	subj := ink.bold(m.clip(subject, col))
	if lines == 1 {
		return pad + subj
	}
	ctx := ink.faint(m.clip(context, col))
	return pad + subj + "\n" + pad + ctx
}

func (v threadView) quoteSelected() string {
	msg := v.selected()
	body := msg.CardText()
	if body == "" {
		return ""
	}
	var b strings.Builder
	b.WriteByte('\n')
	who := mail.DisplayName(msg.From)
	if who == "" {
		who = "someone"
	}
	date := cardDate(msg.Date)
	if date != "" {
		b.WriteString("On ")
		b.WriteString(date)
		b.WriteString(", ")
	}
	b.WriteString(who)
	b.WriteString(" wrote:\n")
	for _, line := range strings.Split(body, "\n") {
		b.WriteString("> ")
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

type termInk struct{}

func (termInk) bold(s string) string {
	if s == "" {
		return ""
	}
	return "\x1b[1m" + s + "\x1b[0m"
}

func (termInk) faint(s string) string {
	if s == "" {
		return ""
	}
	return "\x1b[2m" + s + "\x1b[0m"
}

func (termInk) accent(s string) string {
	if s == "" {
		return ""
	}
	return "\x1b[34m" + s + "\x1b[0m"
}

type cardRenderer struct {
	width    int
	selected bool
	ink      termInk
}

func (r cardRenderer) render(msg mail.Message) threadCard {
	s := mail.Sanitizer{}
	m := cellMeasure{}
	inner := r.width - 2
	if inner < 1 {
		inner = 1
	}
	if inner > r.width {
		inner = r.width
	}
	who := mail.DisplayName(s.String(msg.From))
	if who == "" {
		who = "unknown"
	}
	date := cardDate(s.String(msg.Date))
	head := r.header(who, date, inner)
	body := s.String(msg.CardText())
	var content []string
	content = append(content, head)
	content = append(content, "")
	if body != "" {
		content = append(content, strings.Split(m.wrap(body, inner), "\n")...)
	}
	ruleW := inner
	if ruleW < 1 {
		ruleW = 1
	}
	content = append(content, r.ink.faint(strings.Repeat("─", ruleW)))
	if foot := r.footer(msg, inner); foot != "" {
		content = append(content, foot)
	}
	bar := "  "
	if r.selected {
		bar = r.ink.accent("│") + " "
	}
	lines := make([]string, len(content))
	for i, ln := range content {
		lines[i] = bar + ln
	}
	return threadCard{lines: lines, height: len(lines)}
}

func (r cardRenderer) header(who, date string, inner int) string {
	m := cellMeasure{}
	date = m.clip(date, inner)
	dateW := m.width(date)
	nameW := inner - dateW
	if dateW > 0 {
		nameW--
	}
	if nameW < 1 {
		nameW = min(1, inner)
	}
	name := m.clip(who, nameW)
	gap := inner - m.width(name) - dateW
	if gap < 1 && date != "" && inner > dateW {
		gap = 1
		name = m.clip(who, inner-dateW-1)
		gap = inner - m.width(name) - dateW
	}
	if gap < 0 {
		gap = 0
	}
	return r.ink.bold(name) + strings.Repeat(" ", gap) + r.ink.faint(date)
}

func (r cardRenderer) footer(msg mail.Message, inner int) string {
	s := mail.Sanitizer{}
	m := cellMeasure{}
	var parts []string
	if to := s.String(msg.To); to != "" {
		parts = append(parts, "To  "+to)
	}
	for _, att := range msg.Attachments {
		parts = append(parts, s.Filename(att.Filename))
	}
	if len(parts) == 0 {
		return ""
	}
	return r.ink.faint(m.clip(strings.Join(parts, "  ·  "), inner))
}

func cardDate(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if t, err := netmail.ParseDate(s); err == nil {
		return strings.ToUpper(t.Format("Jan 2"))
	}
	for _, layout := range []string{"Jan 2", "Jan 02", "2 Jan 2006", "2006-01-02", time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return strings.ToUpper(t.Format("Jan 2"))
		}
	}
	return strings.ToUpper(s)
}

type cellMeasure struct{}

func (cellMeasure) width(s string) int {
	return lipgloss.Width(s)
}

func (m cellMeasure) clip(s string, n int) string {
	s = expandTabs(s)
	if n <= 0 {
		return ""
	}
	if m.width(s) <= n {
		return s
	}
	if n == 1 {
		return "…"
	}
	var b strings.Builder
	for _, r := range s {
		next := b.String() + string(r)
		if m.width(next) > n-1 {
			break
		}
		b.WriteRune(r)
	}
	return b.String() + "…"
}

func (m cellMeasure) wrap(s string, width int) string {
	s = expandTabs(s)
	if width < 1 {
		width = 1
	}
	var out []string
	for _, line := range strings.Split(s, "\n") {
		out = append(out, m.wrapLine(line, width)...)
	}
	return strings.Join(out, "\n")
}

func (m cellMeasure) wrapLine(s string, width int) []string {
	if s == "" {
		return []string{""}
	}
	if m.width(s) <= width {
		return []string{s}
	}
	var out []string
	for _, word := range strings.Fields(s) {
		if len(out) == 0 {
			out = append(out, m.breakWord(word, width)...)
			continue
		}
		last := out[len(out)-1]
		if m.width(last)+1+m.width(word) <= width {
			out[len(out)-1] = last + " " + word
			continue
		}
		out = append(out, m.breakWord(word, width)...)
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func (m cellMeasure) breakWord(s string, width int) []string {
	if width < 1 {
		width = 1
	}
	if m.width(s) <= width {
		return []string{s}
	}
	var out []string
	var cur strings.Builder
	for _, r := range s {
		next := cur.String() + string(r)
		if cur.Len() > 0 && m.width(next) > width {
			out = append(out, cur.String())
			cur.Reset()
			cur.WriteRune(r)
			continue
		}
		cur.WriteRune(r)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func expandTabs(s string) string {
	return strings.ReplaceAll(s, "\t", "    ")
}
