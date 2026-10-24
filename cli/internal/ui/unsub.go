package ui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"iridium/internal/keys"
	"iridium/internal/mail"
)

func (m Model) openUnsub() (tea.Model, tea.Cmd) {
	src := m.labelSource()
	if src == nil {
		m.status = "no unsubscribe"
		return m, nil
	}
	u := mail.ParseUnsub(src.ListUnsub, src.ListUnsubPost)
	if u.OffersMailto() {
		return m.openMailtoUnsub(u)
	}
	if !u.OffersPOST() {
		m.status = "no unsubscribe"
		return m, nil
	}
	m.overlay = overlayUnsub
	m.unsub = u
	m.unsubID = src.ID
	return m, nil
}

func (m Model) handleUnsub(k string) (tea.Model, tea.Cmd) {
	switch k {
	case keys.Back:
		m.overlay = overlayNone
		return m, nil
	case keys.Open:
		return m.confirmUnsub()
	}
	return m, nil
}

func (m Model) confirmUnsub() (tea.Model, tea.Cmd) {
	m.overlay = overlayNone
	if m.unsub.OffersMailto() {
		return m.openMailtoUnsub(m.unsub)
	}
	if !m.unsub.OffersPOST() || m.unsubID == "" {
		m.status = "no unsubscribe"
		return m, nil
	}
	id, shown := m.unsubID, m.unsub.HTTP
	m.lastID = id
	m.lastAct = mail.ActUnsub.WithArg(shown)
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if err := m.store.Modify(ctx, id, mail.ActUnsub.WithArg(shown)); err != nil {
			return statusMsg{text: err.Error()}
		}
		return statusMsg{text: mail.ActUnsub.Status(), ok: true}
	}
}

func (m Model) openMailtoUnsub(u mail.Unsub) (tea.Model, tea.Cmd) {
	m.overlay = overlayNone
	m.thread = mail.Thread{}
	m.replyAll = false
	m.forward = false
	m.screen = screenCompose
	m.composeTo = u.MailTo
	m.composeCc = ""
	m.composeSubj = u.MailSubj
	if m.composeSubj == "" {
		m.composeSubj = "unsubscribe"
	}
	m.composeFocus = focusBody
	m.compose.SetValue("")
	m.compose.Placeholder = "Write a message…"
	m.syncComposeFocus()
	return m, nil
}
