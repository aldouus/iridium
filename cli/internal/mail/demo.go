package mail

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"
)

type Memory struct {
	mu      sync.Mutex
	threads []Thread
	history [][]Thread
	Last    SendReq
}

func Demo() *Memory {
	draft := []byte("Iridium draft v2\ncircled sections: intro, API\n")
	return &Memory{threads: []Thread{
		{ID: "1", Sender: "Ada Lovelace", To: "you@local", Subject: "Notes from Tuesday", Snippet: "Can you look at the attached draft before noon?", Body: "Ada Lovelace\nNotes from Tuesday\n\nCan you look at the attached draft before noon?\nI circled the sections that still feel soft.\n\n— Ada", Unread: true, Split: Important, Messages: []Message{
			{ID: "1a", From: "Ada Lovelace <ada@local>", To: "you@local", Cc: `"Hopper, Grace" <grace@local>`, Date: "Oct 21", Body: "Can you look at the attached draft before noon?\nI circled the sections that still feel soft.\n\nSTART OF LONG NOTE\n\nThe outline I sent last week is still the spine.\nThe opening needs a sharper claim.\nThe middle wanders through three similar examples.\nThe close should land on a decision, not a maybe.\n\nI marked the API section in particular.\nThe request shape is fine.\nThe error paths are hand-wavy.\nPlease say if you want those as a table.\n\nThere is a second draft after lunch if this one is too loose.\nI can also cut the historical aside.\n\nThe figures are placeholders.\nI will swap them once the numbers settle.\n\nIf you only have time for one pass, start at the circled blocks.\n\nThe appendix still lists every open question.\nI numbered them so we can point at a line.\nA few are already answered in the margin.\nThe rest need a real decision, not another note.\n\nPlease ignore the old timeline at the end.\nI will replace it after the review.\nThe new one starts at the Wednesday checkpoint.\n\nEND OF LONG NOTE\n\n— Ada"},
			{ID: "1b", From: "You <you@local>", To: "Ada Lovelace <ada@local>", Date: "Oct 21", Body: "Looks good — a few notes inline.\n\nOn Tuesday, Ada Lovelace wrote:\n> Can you look at the attached draft before noon?\n> I circled the sections that still feel soft."},
			{ID: "1c", From: "Ada Lovelace <ada@local>", To: "you@local", Cc: `"Hopper, Grace" <grace@local>`, Date: "Oct 21", HTML: true, Body: "<p>Updated draft is the <b>noon</b> version.</p><p>Please review the circled sections.</p>", Attachments: []Attachment{{Filename: "draft.txt", MimeType: "text/plain", Size: len(draft), Data: draft}}},
		}},
		{ID: "2", Sender: "Grace Hopper", To: "you@local", Subject: "Compiler flag", Snippet: "The new pass lands cleanly on the sample set.", Body: "Grace Hopper\nCompiler flag\n\nThe new pass lands cleanly on the sample set.\nShip it after one more night of fuzzing.", Unread: true, Starred: true, Split: Important},
		{ID: "3", Sender: "Alan Kay", To: "you@local", Subject: "The inbox as a medium", Snippet: "A list should feel like turning a page, not waiting.", Body: "Alan Kay\nThe inbox as a medium\n\nA list should feel like turning a page, not waiting.\nLocal first. Network later.", Split: Important},
		{ID: "4", Sender: "Store", To: "you@local", Subject: "Your receipt", Snippet: "Thanks for your order #1842.", Body: "Store\nYour receipt\n\nThanks for your order #1842.\nIt ships tomorrow.", Split: Other},
		{ID: "5", Sender: "News", To: "you@local", Subject: "Weekly brief", Snippet: "Five things that happened while you were in the thread.", Body: "News\nWeekly brief\n\nFive things that happened while you were in the thread.", Unread: true, Split: Other},
	}}
}

func (m *Memory) snapshot() {
	cp := make([]Thread, len(m.threads))
	copy(cp, m.threads)
	m.history = append(m.history, cp)
}

func (m *Memory) List(_ context.Context, split Split) ([]Thread, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	out := make([]Thread, 0)
	for _, t := range m.threads {
		if match(t, split, now) {
			out = append(out, t)
		}
	}
	return out, nil
}

func match(t Thread, split Split, now time.Time) bool {
	snoozed := !t.Remind.IsZero() && t.Remind.After(now)
	switch split {
	case Important:
		return t.Split == Important && !t.Done && !t.Trash && !t.Spam && !t.Draft && !t.SentBox && !snoozed
	case Other:
		return t.Split == Other && !t.Done && !t.Trash && !t.Spam && !t.Draft && !t.SentBox && !snoozed
	case Starred:
		return t.Starred && !t.Trash
	case Drafts:
		return t.Draft
	case Sent:
		return t.SentBox
	case Done:
		return t.Done && !t.Trash && !t.Spam
	case Reminders:
		return snoozed
	case Muted:
		return t.Muted && !t.Trash
	case SpamBox:
		return t.Spam
	case TrashBox:
		return t.Trash
	case All:
		return !t.Trash && !t.Spam
	default:
		return false
	}
}

func (m *Memory) Get(_ context.Context, id string) (Thread, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.threads {
		if t.ID == id {
			return t.sanitized(), nil
		}
	}
	return Thread{}, fmt.Errorf("not found")
}

func (m *Memory) Modify(_ context.Context, id string, act Action) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, t := range m.threads {
		if t.ID != id {
			continue
		}
		m.snapshot()
		switch act {
		case ActDone:
			m.threads[i].Done = true
			m.threads[i].Unread = false
		case ActUndone:
			m.threads[i].Done = false
		case ActStar:
			m.threads[i].Starred = !t.Starred
		case ActRead:
			m.threads[i].Unread = false
		case ActUnread:
			m.threads[i].Unread = true
		case ActTrash:
			m.threads[i].Trash = true
		case ActSpam:
			m.threads[i].Spam = true
		case ActMute:
			m.threads[i].Muted = true
		case ActRemind:
			m.threads[i].Remind = time.Now().Add(3 * time.Hour)
		}
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *Memory) Send(_ context.Context, req SendReq) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.snapshot()
	req = req.Clean()
	m.Last = req
	m.threads = append(m.threads, Thread{
		ID:      fmt.Sprintf("sent-%d", len(m.threads)+1),
		Sender:  "You",
		To:      req.To,
		Cc:      req.Cc,
		Subject: req.Subject,
		Snippet: Truncate(req.Body, 80),
		Body:    req.Body,
		SentBox: true,
	})
	if req.AndDone && req.ThreadID != "" {
		for i, t := range m.threads {
			if t.ID == req.ThreadID {
				m.threads[i].Done = true
			}
		}
	}
	return nil
}

func (m *Memory) Undo(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.history) == 0 {
		return fmt.Errorf("nothing to undo")
	}
	m.threads = m.history[len(m.history)-1]
	m.history = m.history[:len(m.history)-1]
	return nil
}

func (m *Memory) WriteAttachment(_ context.Context, messageID, attachmentID string, w io.Writer) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.threads {
		for _, msg := range t.Messages {
			if messageID != "" && msg.ID != messageID {
				continue
			}
			for _, a := range msg.Attachments {
				if attachmentID != "" && a.AttachmentID != attachmentID && a.Filename != attachmentID {
					continue
				}
				if len(a.Data) == 0 {
					return fmt.Errorf("attachment download failed")
				}
				_, err := w.Write(a.Data)
				return err
			}
		}
	}
	return fmt.Errorf("attachment download failed")
}
