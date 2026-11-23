package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"iridium/internal/keys"
	"iridium/internal/mail"
)

type cmdItem struct {
	name, keys, alias string
	run               func(Model) (tea.Model, tea.Cmd)
}

func commandItems() []cmdItem {
	return []cmdItem{
		{"compose", "c", "new write", func(m Model) (tea.Model, tea.Cmd) { return m, m.openCompose(composeNew) }},
		{"search", "/", "find", func(m Model) (tea.Model, tea.Cmd) { m.overlay = overlaySearch; return m, nil }},
		{"shortcuts", "?", "help", func(m Model) (tea.Model, tea.Cmd) { m.overlay = overlayHelp; return m, nil }},
		{"undo", "z", "unsend", func(m Model) (tea.Model, tea.Cmd) { m.overlay = overlayNone; return m, m.undoCmd() }},
		{"mark done", "e", "archive", func(m Model) (tea.Model, tea.Cmd) { m.overlay = overlayNone; return m.act(mail.ActDone) }},
		{"mark not done", "shift+e", "unarchive", func(m Model) (tea.Model, tea.Cmd) { m.overlay = overlayNone; return m.act(mail.ActUndone) }},
		{"remind me", "h", "snooze", func(m Model) (tea.Model, tea.Cmd) { m.overlay = overlayNone; return m.act(mail.ActRemind) }},
		{"auto draft", "", "draft a reply", func(m Model) (tea.Model, tea.Cmd) { m.overlay = overlayNone; return m, m.autoDraft() }},
		{"add account", "", "connect", func(m Model) (tea.Model, tea.Cmd) { m.overlay = overlayNone; return m, m.addAccount() }},
		{"star", "s", "", func(m Model) (tea.Model, tea.Cmd) { m.overlay = overlayNone; return m.act(m.starAct()) }},
		{"read or unread", "u", "", func(m Model) (tea.Model, tea.Cmd) { m.overlay = overlayNone; return m.handleList(keys.ReadUnread) }},
		{"trash", "#", "delete", func(m Model) (tea.Model, tea.Cmd) { m.overlay = overlayNone; return m.act(mail.ActTrash) }},
		{"spam", "!", "", func(m Model) (tea.Model, tea.Cmd) { m.overlay = overlayNone; return m.act(mail.ActSpam) }},
		{"mute", "shift+m", "", func(m Model) (tea.Model, tea.Cmd) { m.overlay = overlayNone; return m.act(mail.ActMute) }},
		{"unsubscribe", "ctrl+u", "", func(m Model) (tea.Model, tea.Cmd) { m.overlay = overlayNone; return m.unsubscribe() }},
		{"label", "l", "", func(m Model) (tea.Model, tea.Cmd) { return m.openPrompt("label") }},
		{"move", "v", "", func(m Model) (tea.Model, tea.Cmd) { return m.openPrompt("move") }},
		{"reply all", "enter", "", func(m Model) (tea.Model, tea.Cmd) {
			m.overlay = overlayNone
			return m, m.openCompose(composeReplyAll)
		}},
		{"reply", "r", "", func(m Model) (tea.Model, tea.Cmd) {
			m.overlay = overlayNone
			return m, m.openCompose(composeReply)
		}},
		{"forward", "f", "", func(m Model) (tea.Model, tea.Cmd) {
			m.overlay = overlayNone
			return m, m.openCompose(composeForward)
		}},
		{"go important", "g i", "inbox", func(m Model) (tea.Model, tea.Cmd) { return m.goSplit(mail.Important) }},
		{"go other", "g o", "", func(m Model) (tea.Model, tea.Cmd) { return m.goSplit(mail.Other) }},
		{"go starred", "g s", "", func(m Model) (tea.Model, tea.Cmd) { return m.goSplit(mail.Starred) }},
		{"go drafts", "g d", "", func(m Model) (tea.Model, tea.Cmd) { return m.goSplit(mail.Drafts) }},
		{"go sent", "g t", "", func(m Model) (tea.Model, tea.Cmd) { return m.goSplit(mail.Sent) }},
		{"go done", "g e", "", func(m Model) (tea.Model, tea.Cmd) { return m.goSplit(mail.Done) }},
		{"go reminders", "g h", "", func(m Model) (tea.Model, tea.Cmd) { return m.goSplit(mail.Reminders) }},
		{"go muted", "g m", "", func(m Model) (tea.Model, tea.Cmd) { return m.goSplit(mail.Muted) }},
		{"go all", "g a", "", func(m Model) (tea.Model, tea.Cmd) { return m.goSplit(mail.All) }},
		{"go spam", "g !", "", func(m Model) (tea.Model, tea.Cmd) { return m.goSplit(mail.SpamBox) }},
		{"go trash", "g #", "", func(m Model) (tea.Model, tea.Cmd) { return m.goSplit(mail.TrashBox) }},
		{"go calendar", "g c", "", func(m Model) (tea.Model, tea.Cmd) { return m.goSplit(mail.Calendar) }},
		{"go chat", "g k", "", func(m Model) (tea.Model, tea.Cmd) { return m.goSplit(mail.Chat) }},
		{"schedule send", "", "later", func(m Model) (tea.Model, tea.Cmd) {
			if m.screen != screenCompose {
				m.overlay = overlayNone
				m.status = "open a message first"
				return m, nil
			}
			return m.openPrompt("schedule")
		}},
		{"insert snippet", "ctrl+t", "", func(m Model) (tea.Model, tea.Cmd) {
			if m.screen != screenCompose {
				m.overlay = overlayNone
				m.status = "open a message first"
				return m, nil
			}
			return m.openPrompt("snippet")
		}},
		{"save snippet", "", "", func(m Model) (tea.Model, tea.Cmd) {
			if m.screen != screenCompose {
				m.overlay = overlayNone
				m.status = "open a message first"
				return m, nil
			}
			return m.openPrompt("save snippet")
		}},
	}
}

func (m Model) filteredCommands() []cmdItem {
	q := strings.ToLower(strings.TrimSpace(m.cmdQuery))
	var out []cmdItem
	for _, a := range commandItems() {
		hay := strings.ToLower(a.name + " " + a.keys + " " + a.alias)
		if q == "" || strings.Contains(hay, q) {
			out = append(out, a)
		}
	}
	return out
}

func (m Model) handleCommand(msg tea.KeyMsg, k string) (tea.Model, tea.Cmd) {
	items := m.filteredCommands()
	if k == keys.Back {
		m.overlay = overlayNone
		return m, nil
	}
	if k == keys.Open && len(items) > 0 {
		if m.cmdIdx >= len(items) {
			m.cmdIdx = 0
		}
		next, cmd := items[m.cmdIdx].run(m)
		if mm, ok := next.(Model); ok {
			if mm.overlay == overlayCommand {
				mm.overlay = overlayNone
			}
			return mm, cmd
		}
		return next, cmd
	}
	if k == keys.Next || k == "down" {
		if m.cmdIdx < len(items)-1 {
			m.cmdIdx++
		}
		return m, nil
	}
	if k == keys.Prev || k == "up" {
		if m.cmdIdx > 0 {
			m.cmdIdx--
		}
		return m, nil
	}
	if k == "backspace" {
		if m.cmdQuery != "" {
			m.cmdQuery = m.cmdQuery[:len(m.cmdQuery)-1]
			m.cmdIdx = 0
		}
		return m, nil
	}
	if len(msg.Runes) == 1 && msg.Type == tea.KeyRunes {
		m.cmdQuery += string(msg.Runes)
		m.cmdIdx = 0
	}
	return m, nil
}

func (m Model) viewCommand() string {
	var b strings.Builder
	b.WriteString(m.styles.Title.Render("command"))
	b.WriteString("\n")
	b.WriteString(m.styles.Accent.Render("> " + m.cmdQuery))
	b.WriteString("\n")
	items := m.filteredCommands()
	for i, a := range items {
		if i > 12 {
			break
		}
		line := pad(a.name, 22) + a.keys
		if i == m.cmdIdx {
			b.WriteString(m.styles.RowActive.Render(line))
		} else {
			b.WriteString(m.styles.Row.Render(line))
		}
		b.WriteByte('\n')
	}
	return b.String()
}
