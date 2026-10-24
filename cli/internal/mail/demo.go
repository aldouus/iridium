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
		{ID: "1", Sender: "Ada Lovelace <ada@example.com>", To: "you@local", Subject: "Notes from Tuesday", Snippet: "Can you look at the attached draft before noon?", Body: "Ada Lovelace\nNotes from Tuesday\n\nCan you look at the attached draft before noon?\nI circled the sections that still feel soft.\n\n— Ada", Unread: true, Split: Important},
		{ID: "2", Sender: "Grace Hopper <grace@example.com>", To: "you@local", Subject: "Compiler flag", Snippet: "The new pass lands cleanly on the sample set.", Body: "Grace Hopper\nCompiler flag\n\nThe new pass lands cleanly on the sample set.\nShip it after one more night of fuzzing.", Unread: true, Starred: true, Split: Important, Labels: []string{"compiler"}},
		{ID: "3", Sender: "Alan Kay <alan@example.com>", To: "you@local", Subject: "The inbox as a medium", Snippet: "A list should feel like turning a page, not waiting.", Body: "Alan Kay\nThe inbox as a medium\n\nA list should feel like turning a page, not waiting.\nLocal first. Network later.", Split: Important},
		{ID: "6", Sender: "you@local", To: "Ada Lovelace <ada@example.com>", Subject: "Your notes", Snippet: "Here is the draft back.", Body: "you@local\nYour notes\n\nHere is the draft back.", Split: Important},
		{ID: "4", Sender: "Store <store@example.com>", To: "you@local", Subject: "Your receipt", Snippet: "Thanks for your order #1842.", Body: "Store\nYour receipt\n\nThanks for your order #1842.\nIt ships tomorrow.", Split: Other},
		{ID: "5", Sender: "News <news@example.com>", To: "you@local", Subject: "Weekly brief", Snippet: "Five things that happened while you were in the thread.", Body: "News\nWeekly brief\n\nFive things that happened while you were in the thread.", Unread: true, Split: Other, ListUnsub: "<https://example.com/leave>", ListUnsubPost: "List-Unsubscribe=One-Click"},
		{ID: "7", Sender: "Lists <lists@example.com>", To: "you@local", Subject: "Mailing list", Snippet: "Click to leave the list.", Body: "Lists\nMailing list\n\nClick to leave the list.", Split: Other, ListUnsub: "<mailto:leave%40lists.example.com?subject=unsubscribe%20me>"},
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
		if err := m.threads[i].apply(act); err != nil {
			m.history = m.history[:len(m.history)-1]
			return err
		}
		return nil
	}
	return fmt.Errorf("not found")
}

func (m *Memory) Owner() string { return "you@local" }

func (m *Memory) Send(_ context.Context, req SendReq) error {
	if _, err := req.RFC822(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.snapshot()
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

func (t *Thread) apply(act Action) error {
	switch act.Kind() {
	case ActDone:
		t.Done = true
		t.Unread = false
	case ActUndone:
		t.Done = false
	case ActStar:
		t.Starred = !t.Starred
	case ActRead:
		t.Unread = false
	case ActUnread:
		t.Unread = true
	case ActTrash:
		t.Trash = true
	case ActSpam:
		t.Spam = true
	case ActMute:
		t.Muted = true
	case ActRemind:
		arg := act.Arg()
		if arg == "" {
			return fmt.Errorf("need a time")
		}
		until, err := time.Parse(time.RFC3339, arg)
		if err != nil {
			return fmt.Errorf("bad remind time")
		}
		t.Remind = until
	case ActLabel:
		name := strings.TrimSpace(act.Arg())
		if name == "" {
			return fmt.Errorf("need a label")
		}
		if d := LookupDest(name); d.Kind != DestLabel {
			return fmt.Errorf("reserved name")
		}
		t.AddLabel(name)
	case ActMove:
		return LookupDest(act.Arg()).Apply(t)
	case ActRemoveLabel:
		if act.Arg() != "*" && act.Arg() != "" && !t.HasLabel(act.Arg()) && len(t.Labels) == 0 {
			return fmt.Errorf("no labels")
		}
		if act.Arg() == "*" || act.Arg() == "" {
			if len(t.Labels) == 0 {
				return fmt.Errorf("no labels")
			}
		}
		if act.Arg() != "*" && act.Arg() != "" && !t.HasLabel(act.Arg()) {
			return fmt.Errorf("no labels")
		}
		t.DropLabel(act.Arg())
	case ActUnsub:
		u := ParseUnsub(t.ListUnsub, t.ListUnsubPost)
		if !u.OffersPOST() {
			return fmt.Errorf("no unsubscribe")
		}
		if shown := strings.TrimSpace(act.Arg()); shown != "" && !u.sameHost(Unsub{HTTP: shown, Post: u.Post}.Host()) {
			return fmt.Errorf("unsubscribe: host changed")
		}
		t.Done = true
		t.Unread = false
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
