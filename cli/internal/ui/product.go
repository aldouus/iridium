package ui

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"iridium/internal/mail"
)

func (m Model) submitPrompt(kind, text string) (tea.Model, tea.Cmd) {
	switch kind {
	case "label":
		return m.labelIDs(m.targetIDs(), text, "add")
	case "move":
		return m.labelIDs(m.targetIDs(), text, "move")
	case "remove label":
		if text != "" {
			m.activeLabel = text
		}
		return m.labelIDs(m.targetIDs(), text, "remove")
	case "schedule":
		cmd := m.scheduleCmd(text)
		m.leaveCompose()
		return m, cmd
	case "snippet":
		return m, m.snippetCmd(text)
	case "save snippet":
		return m, m.saveSnippetCmd(text)
	default:
		m.status = strings.TrimSpace(kind + " " + text)
		return m, nil
	}
}

func (m Model) removeLabel(step int) (tea.Model, tea.Cmd) {
	if strings.TrimSpace(m.activeLabel) == "" {
		return m.openPrompt("remove label")
	}
	ids := m.targetIDs()
	if step != 0 {
		next := m.cursor + step
		vis := m.visible()
		if next >= 0 && next < len(vis) {
			m.cursor = next
		}
	}
	return m.labelIDs(ids, m.activeLabel, "remove")
}

func (m Model) labelIDs(ids []string, name, mode string) (tea.Model, tea.Cmd) {
	if mode != "clear" && strings.TrimSpace(name) == "" {
		m.status = "label needs a name"
		return m, nil
	}
	if len(ids) == 0 {
		m.status = "nothing selected"
		return m, nil
	}
	lab, ok := m.store.(mail.Labeler)
	if !ok {
		m.status = "labels unavailable"
		return m, nil
	}
	if mode == "add" || mode == "move" {
		m.activeLabel = name
	}
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		for _, id := range ids {
			if strings.HasPrefix(id, "cal:") || strings.HasPrefix(id, "chat:") {
				return statusMsg("not a message")
			}
			if err := lab.ApplyLabel(ctx, id, name, mode); err != nil {
				return statusMsg(err.Error())
			}
		}
		if mode == "clear" {
			return statusMsg("labels cleared")
		}
		return statusMsg(mode + " " + name)
	}
}

func (m Model) unsubscribe() (tea.Model, tea.Cmd) {
	ids := m.targetIDs()
	u, ok := m.store.(mail.Unsubscriber)
	if !ok || len(ids) == 0 {
		m.status = "unsubscribe unavailable"
		return m, nil
	}
	if m.screen == screenThread {
		m.screen = screenList
	}
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		for _, id := range ids {
			if err := u.Unsubscribe(ctx, id); err != nil {
				return statusMsg(err.Error())
			}
		}
		return statusMsg("unsubscribed")
	}
}

func (m Model) searchCmd(q string) tea.Cmd {
	return func() tea.Msg {
		s, ok := m.store.(mail.Querier)
		if !ok {
			return searchedMsg{err: fmt.Errorf("search unavailable"), q: q}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		threads, err := s.Query(ctx, q)
		return searchedMsg{threads: threads, err: err, q: q}
	}
}

func (m Model) scheduleCmd(when string) tea.Cmd {
	req := m.outgoing(false, false)
	return func() tea.Msg {
		if strings.TrimSpace(req.To) == "" {
			return statusMsg("need a recipient")
		}
		at, err := mail.ParseWhen(when, time.Now())
		if err != nil {
			return statusMsg(err.Error())
		}
		raw, err := mail.BuildRaw(req)
		if err != nil {
			return statusMsg(err.Error())
		}
		s, ok := m.store.(mail.Scheduler)
		if !ok {
			return statusMsg("schedule unavailable")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		threadID := req.ThreadID
		if threadID == "" {
			threadID = "new"
		}
		if err := s.Schedule(ctx, threadID, at, raw); err != nil {
			return statusMsg(err.Error())
		}
		return statusMsg("scheduled " + at.Format(time.RFC822))
	}
}

func (m Model) snippetCmd(name string) tea.Cmd {
	return func() tea.Msg {
		book, ok := m.store.(mail.SnippetBook)
		if !ok {
			return snippetMsg{err: fmt.Errorf("snippets unavailable")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		list, err := book.Snippets(ctx)
		if err != nil {
			return snippetMsg{err: err}
		}
		got, ok := pickSnippet(list, name)
		if !ok {
			return snippetMsg{err: fmt.Errorf("no snippet %s", name)}
		}
		return snippetMsg{text: mail.PlainText(got.Body)}
	}
}

func (m Model) saveSnippetCmd(name string) tea.Cmd {
	body := m.compose.Value()
	return func() tea.Msg {
		if strings.TrimSpace(name) == "" || strings.TrimSpace(body) == "" {
			return statusMsg("snippet needs a name and a body")
		}
		book, ok := m.store.(mail.SnippetBook)
		if !ok {
			return statusMsg("snippets unavailable")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		htmlBody := "<pre>" + html.EscapeString(body) + "</pre>"
		if err := book.SaveSnippet(ctx, name, htmlBody); err != nil {
			return statusMsg(err.Error())
		}
		return statusMsg("snippet saved")
	}
}

func pickSnippet(list []mail.Snippet, name string) (mail.Snippet, bool) {
	name = strings.TrimSpace(strings.ToLower(name))
	if name == "" {
		return mail.Snippet{}, false
	}
	var partial []mail.Snippet
	for _, sn := range list {
		n := strings.ToLower(sn.Name)
		if n == name {
			return sn, true
		}
		if strings.Contains(n, name) {
			partial = append(partial, sn)
		}
	}
	if len(partial) == 1 {
		return partial[0], true
	}
	return mail.Snippet{}, false
}
