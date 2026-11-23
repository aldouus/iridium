package mail

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func rewriteClient(srv *httptest.Server) *http.Client {
	base, _ := url.Parse(srv.URL)
	c := srv.Client()
	next := c.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	c.Transport = hostRewrite{base: base, next: next}
	return c
}

type hostRewrite struct {
	base *url.URL
	next http.RoundTripper
}

func (h hostRewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.URL.Scheme = h.base.Scheme
	req.URL.Host = h.base.Host
	req.Host = h.base.Host
	return h.next.RoundTrip(req)
}

func TestListFollowsNextPage(t *testing.T) {
	var lists int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/threads/") {
			id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
			w.Write([]byte(`{"id":"` + id + `","messages":[{"id":"m","labelIds":["INBOX"],"snippet":"s","payload":{"headers":[{"name":"Subject","value":"Sub ` + id + `"},{"name":"From","value":"a@b.c"}]}}]}`))
			return
		}
		lists++
		if r.URL.Query().Get("pageToken") == "" {
			w.Write([]byte(`{"threads":[{"id":"t1","snippet":"one"}],"nextPageToken":"p2"}`))
			return
		}
		w.Write([]byte(`{"threads":[{"id":"t2","snippet":"two"}]}`))
	}))
	defer srv.Close()
	g := NewGmail("tok")
	g.HTTP = rewriteClient(srv)
	out, err := g.listQuery(context.Background(), "in:inbox", 1)
	if err != nil {
		t.Fatal(err)
	}
	if lists != 2 || len(out) != 2 || out[0].Subject != "Sub t1" || out[1].Subject != "" || out[1].Snippet != "two" {
		t.Fatalf("lists=%d out=%+v", lists, out)
	}
}

func TestApplyLabelCreatesAndMoves(t *testing.T) {
	var sawModify, sawCreate bool
	var modifyBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/labels"):
			w.Write([]byte(`{"labels":[{"id":"INBOX","name":"INBOX"}]}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/labels"):
			sawCreate = true
			w.Write([]byte(`{"id":"Label_9","name":"News"}`))
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/modify"):
			sawModify = true
			b, _ := io.ReadAll(r.Body)
			modifyBody = string(b)
			w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	g := NewGmail("tok")
	g.HTTP = rewriteClient(srv)
	if err := g.ApplyLabel(context.Background(), "t1", "News", "move"); err != nil {
		t.Fatal(err)
	}
	if !sawCreate || !sawModify || !strings.Contains(modifyBody, "Label_9") || !strings.Contains(modifyBody, "INBOX") {
		t.Fatalf("create=%v modify=%v body=%s", sawCreate, sawModify, modifyBody)
	}
}

func TestUnsubscribeFallsBackToOneClick(t *testing.T) {
	var clicked bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/threads/"):
			w.Write([]byte(`{"id":"t1","messages":[{"id":"m9","payload":{"headers":[{"name":"List-Unsubscribe","value":"<https://ex.test/unsub>"},{"name":"List-Unsubscribe-Post","value":"List-Unsubscribe=One-Click"}]}}]}`))
		case strings.HasSuffix(r.URL.Path, "/unsubscribe"):
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/unsub" && r.Method == http.MethodPost:
			b, _ := io.ReadAll(r.Body)
			if string(b) != "List-Unsubscribe=One-Click" {
				t.Fatalf("body %s", b)
			}
			if r.Header.Get("Authorization") != "" {
				t.Fatal("one-click must not send the gmail token")
			}
			clicked = true
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	g := NewGmail("tok")
	g.HTTP = rewriteClient(srv)
	if err := g.UnsubscribeThread(context.Background(), "t1"); err != nil {
		t.Fatal(err)
	}
	if !clicked {
		t.Fatal("one-click was not called")
	}
}

func TestEventsAndSpaces(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/calendar/"):
			w.Write([]byte(`{"items":[{"id":"e1","summary":"Standup","location":"Room","start":{"dateTime":"2026-11-24T15:00:00Z"}}]}`))
		case strings.Contains(r.URL.Path, "/messages"):
			w.Write([]byte(`{"messages":[{"text":"shipping today"}]}`))
		case strings.Contains(r.URL.Path, "/spaces"):
			w.Write([]byte(`{"spaces":[{"name":"spaces/AAA","displayName":"Team"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	g := NewGmail("tok")
	g.HTTP = rewriteClient(srv)
	ev, err := g.Events(context.Background())
	if err != nil || len(ev) != 1 || ev[0].ID != "cal:e1" || ev[0].Subject != "Standup" {
		t.Fatalf("%v %+v", err, ev)
	}
	sp, err := g.Spaces(context.Background())
	if err != nil || len(sp) != 1 || sp[0].Sender != "Team" || sp[0].Subject != "shipping today" {
		t.Fatalf("%v %+v", err, sp)
	}
}
