package ui

import (
	"context"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"iridium/internal/config"
	"iridium/internal/mail"
	"iridium/internal/theme"
)

type composeKind int

const (
	composeNew composeKind = iota
	composeReply
	composeReplyAll
	composeForward
)

type composeField int

const (
	fieldFrom composeField = iota
	fieldTo
	fieldCc
	fieldSubject
	fieldBody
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
	cfg          config.Config
	theme        theme.Theme
	styles       theme.Styles
	store        mail.Store
	screen       screen
	overlay      overlay
	width        int
	height       int
	split        mail.Split
	filter       string
	list         []mail.Thread
	cursor       int
	thread       mail.Thread
	vp           viewport.Model
	compose      textarea.Model
	status       string
	err          string
	gChord       bool
	authing      bool
	selected     map[string]bool
	cmdQuery     string
	cmdIdx       int
	searchQ      string
	prompt       string
	promptTo     string
	replyAll     bool
	forward      bool
	composeKind  composeKind
	composeTo    string
	composeCc    string
	composeSubj  string
	composeFrom  string
	composeFocus composeField
	headerEdited bool
	attachments  []mail.Attachment
	aliases      []mail.Alias
	selfEmail    string
	prev         screen
	lastID       string
	lastAct      mail.Action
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
	}
	return m
}

func (m Model) Init() tea.Cmd {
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

type accountMsg struct {
	email   string
	aliases []mail.Alias
	err     error
}

type clipMsg struct {
	data  []byte
	mime  string
	text  string
	image bool
}

func (m Model) loadList() tea.Msg {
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
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		for _, id := range ids {
			if err := m.store.Modify(ctx, id, act); err != nil {
				return statusMsg(err.Error())
			}
		}
		return statusMsg(string(act))
	}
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
		return m, nil
	case listMsg:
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
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.thread = msg.thread
		m.vp.SetContent(threadBody(msg.thread))
		m.vp.GotoTop()
		m.screen = screenThread
		return m, nil
	case authMsg:
		m.authing = false
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.store = msg.store
		m.screen = screenList
		return m, m.loadList
	case statusMsg:
		m.status = string(msg)
		if m.screen != screenCompose {
			return m, m.loadList
		}
		return m, nil
	case accountMsg:
		if msg.err != nil {
			return m, nil
		}
		m.selfEmail = msg.email
		m.aliases = msg.aliases
		if m.composeFrom == "" {
			m.composeFrom = m.defaultFrom()
		}
		if m.screen == screenCompose && !m.headerEdited && m.thread.ID != "" && m.composeKind != composeNew && m.composeKind != composeForward {
			m.composeTo, m.composeCc = mail.Reply(m.selfAddrs(), m.thread, m.composeKind == composeReplyAll)
		}
		return m, nil
	case clipMsg:
		if m.screen != screenCompose {
			return m, nil
		}
		if msg.image {
			m.attach(msg.data, msg.mime, mailName(msg.mime))
			m.status = "attached image"
			return m, nil
		}
		if msg.text != "" {
			m.insertText(msg.text)
		}
		return m, nil
	case tea.KeyMsg:
		return m.handleKey(msg)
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

func Run(cfg config.Config) error {
	th, err := cfg.ResolveTheme()
	if err != nil {
		return err
	}
	var store mail.Store
	signed := false
	if cfg.Demo {
		store = mail.Demo()
	} else if tok, ok := mail.LoadToken(); ok && time.Now().Before(tok.Expiry.Add(time.Hour)) {
		store = mail.NewGmail(tok.AccessToken)
		signed = true
	}
	p := tea.NewProgram(New(cfg, th, store, signed), tea.WithAltScreen())
	_, err = p.Run()
	return err
}
