package mail

import (
	"context"
	"fmt"
	"strings"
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
	return &Memory{threads: []Thread{
		{ID: "1", Sender: "Ada Lovelace <ada@analytical.engine>", To: "you@local", Subject: "Notes from Tuesday", Snippet: "Can you look at the attached draft before noon?", Body: "Ada Lovelace\nNotes from Tuesday\n\nCan you look at the attached draft before noon?\nI circled the sections that still feel soft.\n\n— Ada", Unread: true, Split: Important},
		{ID: "2", Sender: "Grace Hopper <grace@navy.mil>", To: "you@local", Subject: "Compiler flag", Snippet: "The new pass lands cleanly on the sample set.", Body: "Grace Hopper\nCompiler flag\n\nThe new pass lands cleanly on the sample set.\nShip it after one more night of fuzzing.", Unread: true, Starred: true, Split: Important},
		{ID: "3", Sender: "Alan Kay <alan@vpri.org>", To: "you@local", Subject: "The inbox as a medium", Snippet: "A list should feel like turning a page, not waiting.", Body: "Alan Kay\nThe inbox as a medium\n\nA list should feel like turning a page, not waiting.\nLocal first. Network later.", Split: Important},
		{ID: "4", Sender: "Store <receipts@store.example>", To: "you@local", Subject: "Your receipt", Snippet: "Thanks for your order #1842.", Body: "Store\nYour receipt\n\nThanks for your order #1842.\nIt ships tomorrow.", Split: Other},
		{ID: "5", Sender: "News <brief@news.example>", To: "you@local", Subject: "Weekly brief", Snippet: "Five things that happened while you were in the thread.", Body: "News\nWeekly brief\n\nFive things that happened while you were in the thread.", Unread: true, Split: Other},
	}}
}

func (m *Memory) snapshot() {
	cp := make([]Thread, len(m.threads))
	copy(cp, m.threads)
	m.history = append(m.history, cp)
}

func (m *Memory) List(_ context.Context, split Split) ([]Thread, error) {
	if split == Calendar {
		return []Thread{{
			ID: "cal:demo", Sender: "tomorrow 09:00", Subject: "Standup", Snippet: "Room 4",
			Body: "Standup\ntomorrow 09:00\nRoom 4", Split: Calendar,
		}}, nil
	}
	if split == Chat {
		return []Thread{{
			ID: "chat:spaces/demo", Sender: "Team", Subject: "shipping today", Snippet: "shipping today",
			Body: "Team\n\nshipping today", Split: Chat,
		}}, nil
	}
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
			return t, nil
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
	if strings.TrimSpace(req.To) == "" && !req.Draft {
		return fmt.Errorf("need a recipient")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.snapshot()
	m.Last = req
	th := Thread{
		ID:          fmt.Sprintf("sent-%d", len(m.threads)+1),
		Sender:      "You",
		To:          req.To,
		Cc:          req.Cc,
		Subject:     req.Subject,
		Snippet:     Truncate(req.Body, 80),
		Body:        req.Body,
		Attachments: req.Attachments,
		Draft:       req.Draft,
		SentBox:     !req.Draft,
	}
	m.threads = append(m.threads, th)
	if req.AndDone && !req.Draft && req.ThreadID != "" {
		for i, t := range m.threads {
			if t.ID == req.ThreadID {
				m.threads[i].Done = true
			}
		}
	}
	return nil
}

func (m *Memory) Account(context.Context) (string, []Alias, error) {
	return "you@local", []Alias{{Email: "you@local", Name: "You", Default: true, Primary: true}}, nil
}

func (m *Memory) Query(_ context.Context, q string) ([]Thread, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	q = strings.ToLower(strings.TrimSpace(q))
	var out []Thread
	for _, t := range m.threads {
		blob := strings.ToLower(t.Sender + " " + t.Subject + " " + t.Snippet + " " + t.Body)
		if q == "" || strings.Contains(blob, q) {
			out = append(out, t)
		}
	}
	return out, nil
}

func (m *Memory) ApplyLabel(_ context.Context, id, name, mode string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, t := range m.threads {
		if t.ID == id {
			m.threads[i] = Relabel(t, name, mode)
			return nil
		}
	}
	return fmt.Errorf("not found")
}

func (m *Memory) Unsubscribe(ctx context.Context, id string) error {
	return m.Modify(ctx, id, ActDone)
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
