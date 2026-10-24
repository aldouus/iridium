package ui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"iridium/internal/config"
	"iridium/internal/keys"
	"iridium/internal/mail"
	"iridium/internal/theme"
)

type screen int

const (
	screenSignIn screen = iota
	screenList
	screenThread
	screenCompose
)

type overlay int

const (
	overlayNone overlay = iota
	overlayHelp
	overlayCommand
	overlaySearch
	overlayPrompt
)

type Model struct {
	cfg       config.Config
	theme     theme.Theme
	styles    theme.Styles
	store     mail.Store
	screen    screen
	overlay   overlay
	width     int
	height    int
	split     mail.Split
	filter    string
	list      []mail.Thread
	cursor    int
	thread    mail.Thread
	vp        viewport.Model
	compose   textarea.Model
	status    string
	err       string
	gChord    bool
	authing   bool
	selected  map[string]bool
	cmdQuery  string
	cmdIdx    int
	searchQ   string
	prompt    string
	promptTo  string
	replyAll  bool
	forward   bool
	lastID    string
	lastAct   mail.Action
	busy      string
	spin      int
	helpOff   int
	recovered draftFile
}

func New(cfg config.Config, th theme.Theme, store mail.Store, signedIn bool) Model {
	ta := textarea.New()
	ta.Placeholder = "Write a reply…"
	ta.CharLimit = 0
	m := Model{
		cfg:      cfg,
		theme:    th,
		styles:   th.Styles(),
		store:    store,
		split:    mail.Important,
		vp:       viewport.New(80, 20),
		compose:  ta,
		selected: map[string]bool{},
	}
	if signedIn {
		m.screen = screenList
		m.busy = "Loading list…"
	}
	if d, err := readDraft(); err == nil && strings.TrimSpace(d.Body) != "" {
		m.recovered = d
		m.status = "draft recovered"
	}
	return m
}

func (m Model) Init() tea.Cmd {
	if os.Getenv("IRIDIUM_FORCE_PANIC") == "1" {
		return func() tea.Msg {
			panic("iridium: forced panic (IRIDIUM_FORCE_PANIC)")
		}
	}
	if m.screen == screenList {
		return m.loadList
	}
	return nil
}

type listMsg struct {
	threads []mail.Thread
	err     error
}

type threadMsg struct {
	thread mail.Thread
	err    error
}

type authMsg struct {
	store mail.Store
	err   error
}

type statusMsg string

func (m Model) loadList() tea.Msg {
	if err := probeLoad("list"); err != nil {
		return listMsg{err: err}
	}
	if m.store == nil {
		return listMsg{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	list, err := m.store.List(ctx, m.split)
	return listMsg{threads: list, err: err}
}

func (m Model) loadThread(id string) tea.Cmd {
	return func() tea.Msg {
		if err := probeLoad("thread"); err != nil {
			return threadMsg{err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		th, err := m.store.Get(ctx, id)
		return threadMsg{thread: th, err: err}
	}
}

func (m Model) doAuth() tea.Cmd {
	return func() tea.Msg {
		if m.cfg.Demo || m.cfg.ClientID == "" {
			return authMsg{store: mail.Demo()}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		tok, err := mail.Login(ctx, m.cfg.ClientID, m.cfg.ClientSec)
		if err != nil {
			return authMsg{err: err}
		}
		return authMsg{store: mail.NewGmail(tok.AccessToken)}
	}
}

func (m Model) modify(act mail.Action) tea.Cmd {
	ids := m.targetIDs()
	if len(ids) == 0 {
		return nil
	}
	return func() tea.Msg {
		if err := probeLoad("modify"); err != nil {
			return failMsg{err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		for _, id := range ids {
			if err := m.store.Modify(ctx, id, act); err != nil {
				return failMsg{err: err}
			}
		}
		return statusMsg(string(act))
	}
}

func probeLoad(op string) error {
	if d := os.Getenv("IRIDIUM_LOAD_DELAY"); d != "" {
		if dur, err := time.ParseDuration(d); err == nil && dur > 0 {
			time.Sleep(dur)
		}
	}
	switch os.Getenv("IRIDIUM_FORCE_LOAD_ERR") {
	case op, "1":
		return fmt.Errorf("couldn't load %s", op)
	}
	return nil
}

func spinTick() tea.Cmd {
	return tea.Tick(80*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m Model) undoCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := m.store.Undo(ctx); err == nil {
			return statusMsg("undo")
		}
		if m.lastID == "" {
			return statusMsg("nothing to undo")
		}
		inv := inverse(m.lastAct)
		if inv == "" {
			return statusMsg("nothing to undo")
		}
		if err := m.store.Modify(ctx, m.lastID, inv); err != nil {
			return statusMsg(err.Error())
		}
		return statusMsg("undo")
	}
}

func inverse(act mail.Action) mail.Action {
	switch act {
	case mail.ActDone:
		return mail.ActUndone
	case mail.ActUndone:
		return mail.ActDone
	case mail.ActRead:
		return mail.ActUnread
	case mail.ActUnread:
		return mail.ActRead
	case mail.ActStar:
		return mail.ActStar
	default:
		return ""
	}
}

func (m *Model) current() *mail.Thread {
	vis := m.visible()
	if m.cursor < 0 || m.cursor >= len(vis) {
		return nil
	}
	return &vis[m.cursor]
}

func (m Model) visible() []mail.Thread {
	out := make([]mail.Thread, 0, len(m.list))
	q := strings.ToLower(strings.TrimSpace(m.searchQ))
	for _, t := range m.list {
		if m.filter == "unread" && !t.Unread {
			continue
		}
		if m.filter == "starred" && !t.Starred {
			continue
		}
		if m.filter == "important" && t.Split != mail.Important {
			continue
		}
		if q != "" {
			blob := strings.ToLower(t.Sender + " " + t.Subject + " " + t.Snippet)
			if !strings.Contains(blob, q) {
				continue
			}
		}
		out = append(out, t)
	}
	return out
}

func (m Model) targetIDs() []string {
	var ids []string
	for id, on := range m.selected {
		if on {
			ids = append(ids, id)
		}
	}
	if len(ids) > 0 {
		return ids
	}
	if m.screen == screenThread && m.thread.ID != "" {
		return []string{m.thread.ID}
	}
	if cur := m.current(); cur != nil {
		return []string{cur.ID}
	}
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.vp.Width = max(20, msg.Width)
		m.vp.Height = max(5, msg.Height-3)
		m.compose.SetWidth(max(20, msg.Width-4))
		m.compose.SetHeight(max(6, msg.Height/3))
		m.clampHelp()
		return m, nil
	case busyMsg:
		m.busy = msg.text
		m.err = ""
		return m, spinTick()
	case tickMsg:
		if m.busy == "" {
			return m, nil
		}
		m.spin = (m.spin + 1) % len(spinFrames)
		return m, spinTick()
	case listMsg:
		m.busy = ""
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.list = msg.threads
		if m.cursor >= len(m.visible()) {
			m.cursor = max(0, len(m.visible())-1)
		}
		m.err = ""
		return m, nil
	case threadMsg:
		m.busy = ""
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.thread = msg.thread
		m.vp.SetContent(threadBody(msg.thread))
		m.vp.GotoTop()
		m.screen = screenThread
		m.err = ""
		return m, nil
	case failMsg:
		m.busy = ""
		if msg.err != nil {
			m.err = msg.err.Error()
		}
		return m, nil
	case authMsg:
		m.authing = false
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.store = msg.store
		m.screen = screenList
		m.busy = "Loading list…"
		m.err = ""
		return m, m.loadList
	case statusMsg:
		m.busy = ""
		m.status = string(msg)
		if m.screen != screenCompose {
			m.busy = "Loading list…"
			return m, m.loadList
		}
		return m, nil
	case tea.MouseMsg:
		return m.handleMouse(msg)
	case tea.KeyMsg:
		// ctrl+c quits from every screen, including help. q is list-only.
		if keys.Normalize(msg.String()) == keys.Quit {
			return m, tea.Quit
		}
		if m.overlay == overlayHelp {
			return m.updateHelp(msg)
		}
		if keys.Normalize(msg.String()) == keys.QuitList && m.screen == screenList && m.overlay == overlayNone && !m.gChord {
			return m, tea.Quit
		}
		was := m.screen
		next, cmd := m.handleKey(msg)
		nm := next.(Model)
		if nm.overlay == overlayHelp && m.overlay != overlayHelp {
			nm.helpOff = 0
		}
		nm.syncDraft(was)
		return nm, cmd
	}
	if m.screen == screenThread && m.overlay == overlayNone {
		var cmd tea.Cmd
		m.vp, cmd = m.vp.Update(msg)
		return m, cmd
	}
	if m.screen == screenCompose && m.overlay == overlayNone {
		var cmd tea.Cmd
		m.compose, cmd = m.compose.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	ev := tea.MouseEvent(msg)
	if m.overlay == overlayHelp {
		if ev.IsWheel() {
			if ev.Button == tea.MouseButtonWheelDown {
				m.helpOff++
			} else if ev.Button == tea.MouseButtonWheelUp {
				m.helpOff--
			}
			m.clampHelp()
		}
		return m, nil
	}
	if m.overlay != overlayNone {
		return m, nil
	}
	switch m.screen {
	case screenList:
		if ev.IsWheel() {
			vis := m.visible()
			if ev.Button == tea.MouseButtonWheelDown && m.cursor < len(vis)-1 {
				m.cursor++
			} else if ev.Button == tea.MouseButtonWheelUp && m.cursor > 0 {
				m.cursor--
			}
			return m, nil
		}
		if ev.Button == tea.MouseButtonLeft && ev.Action == tea.MouseActionPress {
			if i := m.listIndexAt(ev.Y); i >= 0 {
				m.cursor = i
				if cur := m.current(); cur != nil {
					m.busy = "Opening thread…"
					m.err = ""
					return m, m.loadThread(cur.ID)
				}
			}
		}
		return m, nil
	case screenThread:
		var cmd tea.Cmd
		m.vp, cmd = m.vp.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) updateHelp(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := keys.Normalize(msg.String())
	switch k {
	case keys.Back, keys.Help:
		m.overlay = overlayNone
		m.helpOff = 0
		return m, nil
	case keys.Next, "down":
		m.helpOff++
	case keys.Prev, "up":
		m.helpOff--
	case keys.PageDown, keys.SpaceDown:
		m.helpOff += m.helpPageSize()
	case keys.PageUp, keys.SpaceUp:
		m.helpOff -= m.helpPageSize()
	case "G":
		m.helpOff = len(helpLines())
	case keys.Top, "home":
		m.helpOff = 0
	}
	m.clampHelp()
	return m, nil
}

func (m Model) listWindow() (off, bodyH int) {
	bodyH = max(1, m.height-2)
	off = m.cursor - bodyH + 1
	if off < 0 {
		off = 0
	}
	if m.cursor < off {
		off = m.cursor
	}
	return off, bodyH
}

func (m Model) listIndexAt(y int) int {
	if y < 1 {
		return -1
	}
	off, bodyH := m.listWindow()
	i := off + y - 1
	vis := m.visible()
	if i < 0 || i >= len(vis) || i >= off+bodyH {
		return -1
	}
	return i
}

func helpLines() []string {
	return strings.Split(strings.TrimRight(keys.Cheatsheet, "\n"), "\n")
}

func (m Model) helpPageSize() int {
	boxH := max(6, m.height-4)
	inner := boxH - 4 - 2 // border, padding, title, hint
	return max(3, inner)
}

func (m *Model) clampHelp() {
	maxOff := max(0, len(helpLines())-m.helpPageSize())
	if m.helpOff > maxOff {
		m.helpOff = maxOff
	}
	if m.helpOff < 0 {
		m.helpOff = 0
	}
}

func threadBody(t mail.Thread) string {
	var b strings.Builder
	b.WriteString(t.Subject)
	b.WriteString("\n")
	if t.Sender != "" {
		b.WriteString("From  ")
		b.WriteString(t.Sender)
		b.WriteString("\n")
	}
	if t.To != "" {
		b.WriteString("To    ")
		b.WriteString(t.To)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(t.Body)
	return b.String()
}

type busyMsg struct{ text string }

type failMsg struct{ err error }

type tickMsg struct{}

var spinFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
