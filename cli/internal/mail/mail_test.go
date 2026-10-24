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
	esc := Message{HTML: true, Body: "hello&#27;]0;entpwn&#7;world"}.Normalized()
	if strings.Contains(esc.Body, "\x1b") || strings.Contains(esc.Body, "\x07") {
		t.Fatalf("escape left in %q", esc.Body)
	}
	if !strings.Contains(esc.Body, "helloworld") && !strings.Contains(esc.Body, "hello") {
		t.Fatalf("lost text %q", esc.Body)
	}
	q := Message{Body: "Looks good.\n\nOn Tuesday, Ada wrote:\n> earlier note"}.Normalized()
	if q.Quote == "" || !strings.Contains(q.Quote, "earlier note") || !strings.Contains(q.Body, "Looks good") {
		t.Fatalf("quote %q / %q", q.Body, q.Quote)
	}
	keep := Message{Body: "Use the operator:\n\n> go test ./...\n\nThen ship it."}.Normalized()
	if !strings.Contains(keep.Body, "Then ship it") || keep.Quote != "" {
		t.Fatalf("mid quote hid text %q / %q", keep.Body, keep.Quote)
	}
	rewrote := Message{Body: "On Friday I rewrote\nthe parser and shipped it"}.Normalized()
	if rewrote.Quote != "" || !strings.Contains(rewrote.Body, "parser") {
		t.Fatalf("rewrote %q / %q", rewrote.Body, rewrote.Quote)
	}
	orig := Message{Body: "thanks\n\n-----Original Message-----\nFrom: Ada\n\nolder text"}.Normalized()
	if !strings.Contains(orig.Quote, "older text") || !strings.Contains(orig.Body, "thanks") {
		t.Fatalf("orig %q / %q", orig.Body, orig.Quote)
	}
	pre := Message{HTML: true, Body: "<pre>line1\n    indented\nline3</pre>"}.Normalized()
	if !strings.Contains(pre.Body, "    indented") || !strings.Contains(pre.Body, "line1") {
		t.Fatalf("pre %q", pre.Body)
	}
	bare := Message{HTML: true, Body: "Price < $5 and pickup > noon"}.Normalized()
	if !strings.Contains(bare.Body, "Price < $5") || !strings.Contains(bare.Body, "noon") {
		t.Fatalf("bare < %q", bare.Body)
	}
	spaced := Message{HTML: true, Body: "<style>css</style > <p>after-space-close</p>"}.Normalized()
	if !strings.Contains(spaced.Body, "after-space-close") {
		t.Fatalf("style closer %q", spaced.Body)
	}
	unclosed := Message{HTML: true, Body: "<style>UNCLOSED<p>tail</p>"}.Normalized()
	if !strings.Contains(unclosed.Body, "tail") {
		t.Fatalf("unclosed style %q", unclosed.Body)
	}
	quoteHTML := Message{HTML: true, Body: "<p>my real reply</p><blockquote>quoted via tag</blockquote>"}.Normalized()
	if !strings.Contains(quoteHTML.Quote, "quoted via tag") || !strings.Contains(quoteHTML.Body, "my real reply") {
		t.Fatalf("blockquote %q / %q", quoteHTML.Body, quoteHTML.Quote)
	}
}
