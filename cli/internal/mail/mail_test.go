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

func TestDemoPagesAndSearch(t *testing.T) {
	m := Demo()
	ctx := context.Background()
	p1, err := m.List(ctx, ListReq{Split: Important})
	if err != nil || len(p1.Threads) != 3 || p1.NextPageToken == "" {
		t.Fatalf("page1 %d token %q %v", len(p1.Threads), p1.NextPageToken, err)
	}
	if p1.Threads[0].Sender != "Ada Lovelace" {
		t.Fatalf("%+v", p1.Threads[0])
	}
	if p1.NextPageToken != p1.Threads[len(p1.Threads)-1].ID {
		t.Fatalf("token %q want last id %q", p1.NextPageToken, p1.Threads[len(p1.Threads)-1].ID)
	}
	p2, err := m.List(ctx, ListReq{Split: Important, PageToken: p1.NextPageToken})
	if err != nil || len(p2.Threads) != 3 {
		t.Fatalf("page2 %d %v", len(p2.Threads), err)
	}
	for _, q := range []string{"zephyr", "needle mailbox", `"in the mailbox"`, "from:zephyr", "subject:needle"} {
		hit, err := m.List(ctx, ListReq{Split: Important, Query: q})
		if err != nil || len(hit.Threads) != 1 {
			t.Fatalf("search %q %d %v", q, len(hit.Threads), err)
		}
		if hit.Threads[0].Sender != "Hidden Zephyr" {
			t.Fatalf("%q %+v", q, hit.Threads[0])
		}
	}
	miss, err := m.List(ctx, ListReq{Split: Important, Query: "from:ada needle"})
	if err != nil || len(miss.Threads) != 0 {
		t.Fatalf("from:ada needle should miss, got %d %v", len(miss.Threads), err)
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
