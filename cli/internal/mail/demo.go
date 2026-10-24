package mail

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"
)

type Memory struct {
	mu       sync.Mutex
	threads  []Thread
	history  [][]Thread
	Last     SendReq
	pageSize int
	pageWait time.Duration
}

func Demo() *Memory {
	m := &Memory{pageSize: 3, threads: []Thread{
		{ID: "1", Sender: "Ada Lovelace", To: "you@local", Subject: "Notes from Tuesday", Snippet: "Can you look at the attached draft before noon?", Body: "Ada Lovelace\nNotes from Tuesday\n\nCan you look at the attached draft before noon?\nI circled the sections that still feel soft.\n\n— Ada", Unread: true, Split: Important},
		{ID: "2", Sender: "Grace Hopper", To: "you@local", Subject: "Compiler flag", Snippet: "The new pass lands cleanly on the sample set.", Body: "Grace Hopper\nCompiler flag\n\nThe new pass lands cleanly on the sample set.\nShip it after one more night of fuzzing.", Unread: true, Starred: true, Split: Important},
		{ID: "3", Sender: "Alan Kay", To: "you@local", Subject: "The inbox as a medium", Snippet: "A list should feel like turning a page, not waiting.", Body: "Alan Kay\nThe inbox as a medium\n\nA list should feel like turning a page, not waiting.\nLocal first. Network later.", Split: Important},
		{ID: "4", Sender: "Store", To: "you@local", Subject: "Your receipt", Snippet: "Thanks for your order #1842.", Body: "Store\nYour receipt\n\nThanks for your order #1842.\nIt ships tomorrow.", Split: Other},
		{ID: "5", Sender: "News", To: "you@local", Subject: "Weekly brief", Snippet: "Five things that happened while you were in the thread.", Body: "News\nWeekly brief\n\nFive things that happened while you were in the thread.", Unread: true, Split: Other},
		{ID: "6", Sender: "Charles Babbage", To: "you@local", Subject: "Difference engine", Snippet: "The next page of figures is ready.", Body: "Charles Babbage\nDifference engine\n\nThe next page of figures is ready.", Split: Important},
		{ID: "7", Sender: "Edsger Dijkstra", To: "you@local", Subject: "Shortest path", Snippet: "A mailbox is a graph. Walk it.", Body: "Edsger Dijkstra\nShortest path\n\nA mailbox is a graph. Walk it.", Split: Important},
		{ID: "8", Sender: "Donald Knuth", To: "you@local", Subject: "The art of paging", Snippet: "Volume two starts after the fold.", Body: "Donald Knuth\nThe art of paging\n\nVolume two starts after the fold.", Split: Important},
		{ID: "9", Sender: "Hidden Zephyr", To: "you@local", Subject: "Needle in the mailbox", Snippet: "This zephyr note is not on the first page.", Body: "Hidden Zephyr\nNeedle in the mailbox\n\nThis zephyr note is not on the first page.", Unread: true, Split: Important},
	}}
	if v := os.Getenv("IRIDIUM_DEMO_PAGE_WAIT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			m.pageWait = d
		}
	}
	return m
}

func (m *Memory) afterToken(matched []Thread, token string) int {
	if token == "" {
		return 0
	}
	for i, t := range matched {
		if t.ID == token {
			return i + 1
		}
	}
	return 0
}

func (m *Memory) snapshot() {
	cp := make([]Thread, len(m.threads))
	copy(cp, m.threads)
	m.history = append(m.history, cp)
}

func (m *Memory) pageLimit(req ListReq) int {
	if req.MaxResults > 0 {
		return req.MaxResults
	}
	if m.pageSize > 0 {
		return m.pageSize
	}
	return 3
}

func (m *Memory) List(_ context.Context, req ListReq) (ListPage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	matched := make([]Thread, 0)
	for _, t := range m.threads {
		if match(t, req.Split, now) && t.matchesQuery(req.Query) {
			matched = append(matched, t)
		}
	}
	if req.PageToken != "" && m.pageWait > 0 {
		time.Sleep(m.pageWait)
	}
	off := m.afterToken(matched, req.PageToken)
	if off > len(matched) {
		off = len(matched)
	}
	end := off + m.pageLimit(req)
	if end > len(matched) {
		end = len(matched)
	}
	page := ListPage{Threads: append([]Thread(nil), matched[off:end]...)}
	if end < len(matched) && end > off {
		page.NextPageToken = matched[end-1].ID
	}
	return page, nil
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
