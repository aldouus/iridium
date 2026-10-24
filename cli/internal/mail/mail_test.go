package mail

import (
	"context"
	"strings"
	"testing"
)

func TestDemoSplitsAndDone(t *testing.T) {
	m := Demo()
	ctx := context.Background()
	imp, err := m.List(ctx, Important)
	if err != nil || len(imp) != 3 {
		t.Fatalf("important %d %v", len(imp), err)
	}
	oth, err := m.List(ctx, Other)
	if err != nil || len(oth) != 2 {
		t.Fatalf("other %d %v", len(oth), err)
	}
	if err := m.Modify(ctx, "1", ActDone); err != nil {
		t.Fatal(err)
	}
	imp, _ = m.List(ctx, Important)
	if len(imp) != 2 {
		t.Fatalf("after done %d", len(imp))
	}
	if err := m.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	imp, _ = m.List(ctx, Important)
	if len(imp) != 3 {
		t.Fatalf("after undo %d", len(imp))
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

func TestHTMLOnlyMessageReadable(t *testing.T) {
	msg := Message{HTML: true, Body: "<p>Updated draft is the <b>noon</b> version.</p><p>Please review.</p>"}.Normalized()
	if strings.Contains(msg.Body, "<") {
		t.Fatalf("html left in %q", msg.Body)
	}
	if !strings.Contains(msg.Body, "noon version") || !strings.Contains(msg.Body, "Please review") {
		t.Fatalf("%q", msg.Body)
	}
}
