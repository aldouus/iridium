package memory

import (
	"testing"

	"mail/internal/domain"
)

func TestReminderRoundTrip(t *testing.T) {
	s := New()
	got := s.PutReminder(domain.Reminder{AccountID: "a", ThreadID: "t", FireAt: 1})
	if got.ID == "" || got.State != "active" {
		t.Fatalf("put: %+v", got)
	}
	list := s.ListReminders("a")
	if len(list) != 1 {
		t.Fatalf("list len %d", len(list))
	}
	if !s.DeleteReminder("a", got.ID) {
		t.Fatal("delete failed")
	}
	if s.DeleteReminder("a", got.ID) {
		t.Fatal("double delete")
	}
}

func TestAutoDraftKeyedByThread(t *testing.T) {
	s := New()
	s.PutAutoDraft(domain.AutoDraft{AccountID: "a", ThreadID: "t", Type: "response", State: "pending"})
	s.PutAutoDraft(domain.AutoDraft{AccountID: "a", ThreadID: "t", Type: "response", State: "ready"})
	d, ok := s.GetAutoDraft("a", "t")
	if !ok || d.State != "ready" {
		t.Fatalf("got %+v ok=%v", d, ok)
	}
	if n := len(s.ListAutoDrafts("a")); n != 1 {
		t.Fatalf("expected 1 draft, got %d", n)
	}
}
