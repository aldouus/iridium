package mail

import (
	"context"
	"testing"
)

func TestDemoSplitsAndDone(t *testing.T) {
	m := Demo()
	ctx := context.Background()
	imp, err := m.List(ctx, ListReq{Split: Important, MaxResults: 100})
	if err != nil || len(imp.Threads) != 7 {
		t.Fatalf("important %d %v", len(imp.Threads), err)
	}
	oth, err := m.List(ctx, ListReq{Split: Other, MaxResults: 100})
	if err != nil || len(oth.Threads) != 2 {
		t.Fatalf("other %d %v", len(oth.Threads), err)
	}
	if err := m.Modify(ctx, "1", ActDone); err != nil {
		t.Fatal(err)
	}
	imp, _ = m.List(ctx, ListReq{Split: Important, MaxResults: 100})
	if len(imp.Threads) != 6 {
		t.Fatalf("after done %d", len(imp.Threads))
	}
	if err := m.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	imp, _ = m.List(ctx, ListReq{Split: Important, MaxResults: 100})
	if len(imp.Threads) != 7 {
		t.Fatalf("after undo %d", len(imp.Threads))
	}
}

func TestSendReplyAll(t *testing.T) {
	m := Demo()
	th, _ := m.Get(context.Background(), "1")
	to, _ := Recipients(th, true)
	if to == "" {
		t.Fatal("empty recipients")
	}
	if err := m.Send(context.Background(), SendReq{ThreadID: "1", To: to, Subject: "Re: Notes", Body: "ok", ReplyAll: true}); err != nil {
		t.Fatal(err)
	}
	if m.Last.Body != "ok" {
		t.Fatalf("%+v", m.Last)
	}
}

func TestTruncateRunes(t *testing.T) {
	if got := Truncate("one two three four", 8); got != "one two…" {
		t.Fatalf("%q", got)
	}
}
