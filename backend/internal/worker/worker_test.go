package worker

import (
	"context"
	"testing"
	"time"

	"mail/internal/auth"
	"mail/internal/domain"
	"mail/internal/realtime"
	"mail/internal/store/memory"
)

type stubMail struct {
	sends  int
	drafts int
	thread string
}

func (s *stubMail) SendRaw(_ context.Context, _, _ string, threadID string) error {
	s.sends++
	s.thread = threadID
	return nil
}

func (s *stubMail) CreateDraft(context.Context, string, string, string) (string, error) {
	s.drafts++
	return "gd1", nil
}

func TestTickFiresReminderMarksOutboxAndFailsDraftWithoutMail(t *testing.T) {
	st := memory.New()
	hub := realtime.NewHub()
	w := New(st, hub, nil, nil)
	st.PutReminder(domain.Reminder{AccountID: "a@x.com", ThreadID: "t", FireAt: 1, State: "active"})
	st.PutOutbox(domain.OutboxItem{AccountID: "a@x.com", ThreadID: "t", SendAt: 1, State: "held"})
	st.PutAutoDraft(domain.AutoDraft{AccountID: "a@x.com", ThreadID: "t", State: "pending"})

	ch, unsub := hub.Subscribe("a@x.com")
	defer unsub()
	w.Tick(context.Background(), time.Unix(10, 0))

	r, _ := st.GetReminder("a@x.com", st.ListReminders("a@x.com")[0].ID)
	if r.State != "fired" {
		t.Fatalf("reminder %s", r.State)
	}
	item := st.ListOutbox("a@x.com")[0]
	if item.State != "due" {
		t.Fatalf("outbox %s", item.State)
	}
	d, _ := st.GetAutoDraft("a@x.com", "t")
	if d.State != "failed" {
		t.Fatalf("draft %s", d.State)
	}

	seen := map[string]int{}
	for i := 0; i < 2; i++ {
		ev := <-ch
		seen[ev.Type]++
	}
	if seen[domain.EventReminderFired] != 1 || seen[domain.EventOutboxChanged] != 1 {
		t.Fatalf("events %+v", seen)
	}
}

func TestTickSendsRawAndCreatesDraft(t *testing.T) {
	st := memory.New()
	u := st.PutUser(domain.User{CreatedAt: 1})
	st.PutAccount(domain.GoogleAccount{UserID: u.ID, Email: "a@x.com", AccessToken: "tok", RefreshToken: "r", TokenExpiry: time.Now().Add(time.Hour).Unix()})
	svc := auth.New(st, &auth.FakeGoogle{}, "")
	mail := &stubMail{}
	w := New(st, realtime.NewHub(), svc, mail)

	st.PutOutbox(domain.OutboxItem{AccountID: "a@x.com", ThreadID: "t", SendAt: 1, State: "held", Raw: "Subject: hi\r\n\r\nbody"})
	st.PutAutoDraft(domain.AutoDraft{AccountID: "a@x.com", ThreadID: "t", State: "pending", Type: "response"})
	w.Tick(context.Background(), time.Unix(10, 0))

	if mail.sends != 1 || mail.drafts != 1 || mail.thread != "t" {
		t.Fatalf("mail %+v", mail)
	}
	if st.ListOutbox("a@x.com")[0].State != "sent" {
		t.Fatal("outbox")
	}
	d, _ := st.GetAutoDraft("a@x.com", "t")
	if d.State != "ready" || d.GmailDraftID != "gd1" {
		t.Fatalf("draft %+v", d)
	}
}
