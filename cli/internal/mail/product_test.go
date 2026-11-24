package mail

import (
	"strings"
	"testing"
	"time"
)

func TestAwaitingReplyMatchesSelf(t *testing.T) {
	th := Thread{ID: "t", LastFrom: "Me <me@x.com>", Sender: "Them <them@x.com>"}
	if !AwaitingReply(th, []string{"me@x.com"}) {
		t.Fatal("expected awaiting reply")
	}
	th.LastFrom = "Them <them@x.com>"
	if AwaitingReply(th, []string{"me@x.com"}) {
		t.Fatal("their reply is not awaiting")
	}
	if AwaitingReply(Thread{ID: "cal:1", LastFrom: "me@x.com"}, []string{"me@x.com"}) {
		t.Fatal("calendar is not mail")
	}
}

func TestParseWhen(t *testing.T) {
	now := time.Date(2026, 11, 23, 15, 0, 0, 0, time.UTC)
	got, err := ParseWhen("2h", now)
	if err != nil || !got.Equal(now.Add(2*time.Hour)) {
		t.Fatalf("2h %v %v", got, err)
	}
	got, err = ParseWhen("1d", now)
	if err != nil || !got.Equal(now.Add(24*time.Hour)) {
		t.Fatalf("1d %v %v", got, err)
	}
	got, err = ParseWhen("tomorrow", now)
	if err != nil || got.Hour() != 8 || got.Day() != 24 {
		t.Fatalf("tomorrow %v %v", got, err)
	}
	if _, err := ParseWhen("noon", now); err == nil {
		t.Fatal("expected error")
	}
}

func TestApplyTrackingRewritesLinksAndPixel(t *testing.T) {
	htmlBody := `<html><body><pre>see https://ex.test/a</pre></body></html>`
	got := ApplyTracking(htmlBody, "https://mail.test/o/p", map[string]string{
		"https://ex.test/a": "https://mail.test/c/a",
	})
	if !strings.Contains(got, `href="https://mail.test/c/a"`) || !strings.Contains(got, `src="https://mail.test/o/p"`) {
		t.Fatalf("%s", got)
	}
}

func TestRelabelMoveDropsInbox(t *testing.T) {
	next := Relabel(Thread{Labels: []string{"INBOX", "UNREAD"}}, "News", "move")
	if hasLabel(next.Labels, "INBOX") || !hasLabel(next.Labels, "name:news") || !next.Done {
		t.Fatalf("%+v", next)
	}
	cleared := Relabel(next, "", "clear")
	if hasLabel(cleared.Labels, "name:news") || !hasLabel(cleared.Labels, "UNREAD") {
		t.Fatalf("%+v", cleared)
	}
}

func TestLinkWrapKeepsFullTarget(t *testing.T) {
	url := "https://ex.test/" + strings.Repeat("a", 40)
	got := LinkWrap("go "+url, 16)
	if strings.Count(got, "\x1b]8;;"+url+"\x1b\\") < 2 {
		t.Fatalf("wrapped link is not selectable on every line:\n%s", got)
	}
	name := OSCWrap("report.pdf", strings.Repeat("report.pdf ", 4), 10)
	if strings.Count(name, "\x1b]8;;report.pdf\x1b\\") < 2 {
		t.Fatalf("wrapped name:\n%s", name)
	}
}

func TestHTTPLinks(t *testing.T) {
	got := HTTPLinks("see https://ex.test/a, and https://ex.test/a")
	if len(got) != 1 || got[0] != "https://ex.test/a" {
		t.Fatalf("%v", got)
	}
}
