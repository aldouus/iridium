package box

import (
	"context"
	"fmt"
	"testing"
	"time"

	"iridium/internal/mail"
)

type fakeSync struct {
	offline bool
	perm    bool
	failN   int
	pull    Pull
	pushed  []Op
	reminds int
	search  []mail.Thread
}

func (f *fakeSync) Pull(context.Context, string) (Pull, error) {
	if f.offline {
		return Pull{}, fmt.Errorf("offline")
	}
	return f.pull, nil
}

func (f *fakeSync) Push(_ context.Context, op Op) error {
	f.pushed = append(f.pushed, op)
	if f.perm {
		return &mail.APIError{Op: "modify", Status: 400}
	}
	if f.failN > 0 {
		f.failN--
		return &mail.APIError{Op: "modify", Status: 503}
	}
	return nil
}

func (f *fakeSync) Hydrate(context.Context, string) (mail.Thread, error) {
	return mail.Thread{}, fmt.Errorf("offline")
}

func (f *fakeSync) Remind(context.Context, string, time.Time) (string, error) {
	f.reminds++
	if f.perm {
		return "", &mail.APIError{Op: "remind", Status: 400}
	}
	if f.failN > 0 {
		f.failN--
		return "", fmt.Errorf("offline")
	}
	return "rem-1", nil
}

func (f *fakeSync) CancelRemind(context.Context, string) error { return nil }

func (f *fakeSync) Search(context.Context, string) ([]mail.Thread, error) {
	return f.search, nil
}

func inbox() mail.Thread {
	return mail.Thread{ID: "t1", Subject: "Hello", Labels: []string{"INBOX", "UNREAD"}, Snippet: "hi"}
}

func TestModifyStaysLocalWhenGmailIsDown(t *testing.T) {
	f := &fakeSync{failN: 1, pull: Pull{History: "9", Threads: []mail.Thread{inbox()}}}
	b, err := NewMemory(f)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := b.List(ctx, mail.Important); err != nil {
		t.Fatal(err)
	}
	if err := b.Modify(ctx, "t1", mail.ActDone); err != nil {
		t.Fatal(err)
	}
	th, err := b.Get(ctx, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if !th.Done || len(f.pushed) != 1 {
		t.Fatalf("done=%v pushes=%d", th.Done, len(f.pushed))
	}
	f.offline = true
	list, err := b.List(ctx, mail.Important)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("done thread still in important: %+v", list)
	}
	done, err := b.List(ctx, mail.Done)
	if err != nil || len(done) != 1 {
		t.Fatalf("done list %v %+v", err, done)
	}
}

func TestPermanentFailureRollsBack(t *testing.T) {
	f := &fakeSync{perm: true, pull: Pull{History: "1", Threads: []mail.Thread{inbox()}}}
	b, err := NewMemory(f)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := b.List(ctx, mail.Important); err != nil {
		t.Fatal(err)
	}
	if err := b.Modify(ctx, "t1", mail.ActDone); err == nil {
		t.Fatal("expected permanent error")
	}
	th, err := b.Get(ctx, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if th.Done || !contains(th.Labels, "INBOX") {
		t.Fatalf("rolled back? %+v", th)
	}
}

func TestUndoDropsUnsentChange(t *testing.T) {
	f := &fakeSync{failN: 5, pull: Pull{History: "1", Threads: []mail.Thread{inbox()}}}
	b, err := NewMemory(f)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := b.List(ctx, mail.Important); err != nil {
		t.Fatal(err)
	}
	if err := b.Modify(ctx, "t1", mail.ActStar); err != nil {
		t.Fatal(err)
	}
	if err := b.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	th, err := b.Get(ctx, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if th.Starred {
		t.Fatal("undo left the star")
	}
	f.failN = 0
	f.offline = true
	if _, err := b.List(ctx, mail.Important); err != nil {
		t.Fatal(err)
	}
	if len(f.pushed) != 1 {
		t.Fatalf("undo should not push again, pushed %d", len(f.pushed))
	}
}

func contains(labels []string, want string) bool {
	for _, l := range labels {
		if l == want {
			return true
		}
	}
	return false
}

func TestApplyLabelQueuesAndRelabels(t *testing.T) {
	f := &fakeSync{pull: Pull{History: "1", Threads: []mail.Thread{inbox()}}}
	b, err := NewMemory(f)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := b.List(ctx, mail.Important); err != nil {
		t.Fatal(err)
	}
	if err := b.ApplyLabel(ctx, "t1", "News", "move"); err != nil {
		t.Fatal(err)
	}
	if len(f.pushed) != 1 || f.pushed[0].Kind != "label" || string(f.pushed[0].Action) != "move" || f.pushed[0].Add[0] != "News" {
		t.Fatalf("%+v", f.pushed)
	}
	th, err := b.Get(ctx, "t1")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range th.Labels {
		if l == "name:news" || l == "INBOX" {
			if l == "INBOX" {
				t.Fatalf("inbox still on %+v", th.Labels)
			}
			found = true
		}
	}
	if !found {
		t.Fatalf("labels %+v", th.Labels)
	}
}

func TestQuerySavesGmailResults(t *testing.T) {
	f := &fakeSync{search: []mail.Thread{{ID: "q1", Subject: "needle", Snippet: "hay", Labels: []string{"INBOX", "UNREAD"}}}}
	b, err := NewMemory(f)
	if err != nil {
		t.Fatal(err)
	}
	got, err := b.Query(context.Background(), "needle")
	if err != nil || len(got) != 1 || got[0].Subject != "needle" {
		t.Fatalf("%v %+v", err, got)
	}
	th, err := b.Get(context.Background(), "q1")
	if err != nil || th.Subject != "needle" {
		t.Fatalf("%v %+v", err, th)
	}
}
