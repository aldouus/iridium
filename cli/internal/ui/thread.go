package ui

import (
	"strings"
	"time"
	"unicode/utf8"

	netmail "net/mail"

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
	cards  []threadCard
}

type threadCard struct {
	lines  []string
	height int
}

func newThreadView(t mail.Thread) threadView {
	msgs := append([]mail.Message(nil), t.Messages...)
	if len(msgs) == 0 {
		n := mail.Message{From: t.Sender, To: t.To, Body: stripRepeatedHeader(t)}.Normalized()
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
}

func (v threadView) columnWidth() int {
	w := v.width
	if w > maxColumn {
		w = maxColumn
	}
	if w < 20 {
		return max(1, v.width)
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
		return true
	}
	return false
}

func (v *threadView) prev() bool {
	if v.sel > 0 {
		v.sel--
		v.inner = 0
		return true
	}
	return false
}

func (v *threadView) selectFirst() {
	v.sel = 0
	v.inner = 0
}

func (v *threadView) selectLast() {
	if n := len(v.msgs); n > 0 {
		v.sel = n - 1
	}
	v.inner = 0
}

func (v *threadView) scrollInner(delta int) {
	v.layout()
	if v.sel < 0 || v.sel >= len(v.cards) {
		return
	}
	maxInner := v.cards[v.sel].height - v.height
	if maxInner < 0 {
		maxInner = 0
	}
	v.inner += delta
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

func (v *threadView) layout() {
	col := v.columnWidth()
	v.cards = v.cards[:0]
	ink := termInk{}
	for i, msg := range v.msgs {
		c := cardRenderer{width: col, selected: i == v.sel, ink: ink}.render(msg)
		v.cards = append(v.cards, c)
	}
}

func (v threadView) stack() (lines []string, tops []int, total int) {
	y := 0
	for i, c := range v.cards {
		tops = append(tops, y)
		lines = append(lines, c.lines...)
		y += c.height
		if i < len(v.cards)-1 {
			for g := 0; g < cardGap; g++ {
				lines = append(lines, "")
				y++
			}
		}
	}
	return lines, tops, y
}

func (v *threadView) recenter() {
	if len(v.cards) == 0 || v.sel < 0 || v.sel >= len(v.cards) {
		v.inner = 0
		return
	}
	maxInner := v.cards[v.sel].height - v.height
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

func (v *threadView) offset() int {
	if len(v.cards) == 0 {
		return 0
	}
	_, tops, total := v.stack()
	i := v.sel
	if i < 0 {
		i = 0
	}
	if i >= len(v.cards) {
		i = len(v.cards) - 1
	}
	cardH := v.cards[i].height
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

func (v *threadView) View() string {
	v.layout()
	v.recenter()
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
	pad := strings.Repeat(" ", v.columnPad())
	for i, ln := range visible {
		visible[i] = pad + ln
	}
	return strings.Join(visible, "\n")
}

func (v threadView) headerLines(subject, context string) string {
	ink := termInk{}
	col := v.columnWidth()
	pad := strings.Repeat(" ", v.columnPad())
	subj := ink.bold(clip(subject, col))
	ctx := ink.faint(clip(context, col))
	return pad + subj + "\n" + pad + ctx
}

func (v threadView) replyAddresses(replyAll bool) (to, cc string) {
	msg := v.selected()
	var list addrList
	if replyAll {
		list.add(msg.From)
		list.add(msg.To)
	} else {
		list.add(msg.From)
	}
	list.dropOwner()
	return list.String(), ""
}

func (v threadView) quoteSelected() string {
	msg := v.selected()
	body := strings.TrimSpace(msg.Body)
	if body == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n")
	who := msg.From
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

type addrList struct {
	seen  map[string]bool
	items []string
}

func (a *addrList) add(raw string) {
	if a.seen == nil {
		a.seen = map[string]bool{}
	}
	for _, part := range strings.Split(raw, ",") {
		s := strings.TrimSpace(part)
		if s == "" {
			continue
		}
		key := strings.ToLower(s)
		if a.seen[key] {
			continue
		}
		a.seen[key] = true
		a.items = append(a.items, s)
	}
}

func (a *addrList) dropOwner() {
	out := a.items[:0]
	for _, s := range a.items {
		if ownerAddr(s) {
			delete(a.seen, strings.ToLower(s))
			continue
		}
		out = append(out, s)
	}
	a.items = out
}

func (a addrList) String() string {
	return strings.Join(a.items, ", ")
}

func ownerAddr(s string) bool {
	n := strings.ToLower(strings.TrimSpace(s))
	if n == "you" || n == "you@local" {
		return true
	}
	return strings.Contains(n, "you@local")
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
	inner := r.width - 2
	if inner < 8 {
		inner = 8
	}
	who := s.String(msg.From)
	if who == "" {
		who = "unknown"
	}
	date := cardDate(s.String(msg.Date))
	head := r.header(who, date, inner)
	body := s.String(msg.Body)
	if msg.Quote != "" {
		body = strings.TrimSpace(body + "\n\n" + s.String(msg.Quote))
	}
	var content []string
	content = append(content, head)
	content = append(content, "")
	if body != "" {
		content = append(content, strings.Split(wrapText(body, inner), "\n")...)
	}
	content = append(content, r.ink.faint(strings.Repeat("─", inner)))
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
	dateW := utf8.RuneCountInString(date)
	nameW := inner - dateW
	if dateW > 0 {
		nameW--
	}
	if nameW < 1 {
		nameW = 1
	}
	name := clip(who, nameW)
	gap := inner - utf8.RuneCountInString(name) - dateW
	if gap < 1 && date != "" {
		gap = 1
		name = clip(who, inner-dateW-1)
		gap = inner - utf8.RuneCountInString(name) - dateW
	}
	if gap < 0 {
		gap = 0
	}
	return r.ink.bold(name) + strings.Repeat(" ", gap) + r.ink.faint(date)
}

func (r cardRenderer) footer(msg mail.Message, inner int) string {
	s := mail.Sanitizer{}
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
	return r.ink.faint(clip(strings.Join(parts, "  ·  "), inner))
}

func clip(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	runes := []rune(s)
	if n < 2 {
		return string(runes[:n])
	}
	return string(runes[:n-1]) + "…"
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

func wrapText(s string, width int) string {
	if width < 1 {
		width = 1
	}
	var out []string
	for _, line := range strings.Split(s, "\n") {
		out = append(out, wrapLine(line, width)...)
	}
	return strings.Join(out, "\n")
}

func wrapLine(s string, width int) []string {
	if s == "" {
		return []string{""}
	}
	if utf8.RuneCountInString(s) <= width {
		return []string{s}
	}
	var out []string
	for _, word := range strings.Fields(s) {
		if len(out) == 0 {
			out = append(out, breakWord(word, width)...)
			continue
		}
		last := out[len(out)-1]
		if utf8.RuneCountInString(last)+1+utf8.RuneCountInString(word) <= width {
			out[len(out)-1] = last + " " + word
			continue
		}
		out = append(out, breakWord(word, width)...)
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func breakWord(s string, width int) []string {
	if width < 1 {
		width = 1
	}
	runes := []rune(s)
	if len(runes) <= width {
		return []string{s}
	}
	var out []string
	for len(runes) > 0 {
		n := width
		if n > len(runes) {
			n = len(runes)
		}
		out = append(out, string(runes[:n]))
		runes = runes[n:]
	}
	return out
}
