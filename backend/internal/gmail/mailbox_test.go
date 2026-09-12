package gmail

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseThreadHeadersAndBody(t *testing.T) {
	body := base64.URLEncoding.EncodeToString([]byte("look at this"))
	raw, _ := json.Marshal(map[string]any{
		"id": "t1",
		"messages": []map[string]any{
			{
				"snippet":  "look",
				"labelIds": []string{"INBOX", "UNREAD", "STARRED"},
				"payload": map[string]any{
					"headers": []map[string]string{
						{"name": "From", "value": "Ada Lovelace"},
						{"name": "To", "value": "you@x.com"},
						{"name": "Subject", "value": "Notes"},
						{"name": "Date", "value": "Tue"},
					},
					"body": map[string]string{"data": body},
				},
			},
		},
	})
	th, err := parseThread("t1", raw)
	if err != nil {
		t.Fatal(err)
	}
	if th.Sender != "Ada Lovelace" || th.Subject != "Notes" || !th.Unread || !th.Starred {
		t.Fatalf("%+v", th)
	}
	if !strings.Contains(th.Body, "look at this") {
		t.Fatalf("body %q", th.Body)
	}
}

func TestListGetModifyAgainstGmailHTTP(t *testing.T) {
	body := base64.RawURLEncoding.EncodeToString([]byte("hi"))
	threadJSON, _ := json.Marshal(map[string]any{
		"id": "abc",
		"messages": []map[string]any{
			{
				"snippet":  "hi",
				"labelIds": []string{"INBOX"},
				"payload": map[string]any{
					"headers": []map[string]string{
						{"name": "From", "value": "Ada"},
						{"name": "Subject", "value": "Hi"},
					},
					"body": map[string]string{"data": body},
				},
			},
		},
	})
	var modified string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "auth", http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/gmail/v1/users/me/threads" && r.URL.Query().Get("q") == splitQuery["important"]:
			_ = json.NewEncoder(w).Encode(map[string]any{"threads": []map[string]string{{"id": "abc", "snippet": "hi"}}})
		case r.Method == http.MethodGet && r.URL.Path == "/gmail/v1/users/me/threads/abc":
			_, _ = w.Write(threadJSON)
		case r.Method == http.MethodPost && r.URL.Path == "/gmail/v1/users/me/threads/abc/modify":
			b, _ := io.ReadAll(r.Body)
			modified = string(b)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := &Client{HTTP: srv.Client(), Base: srv.URL}
	list, err := c.ListThreads(context.Background(), "tok", "important")
	if err != nil || len(list) != 1 || list[0].Subject != "Hi" || list[0].Split != "important" {
		t.Fatalf("list %+v %v", list, err)
	}
	if err := c.ModifyThread(context.Background(), "tok", "abc", "done"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(modified, "INBOX") {
		t.Fatalf("modify %s", modified)
	}
}

func TestUnknownSplit(t *testing.T) {
	c := New()
	if _, err := c.ListThreads(context.Background(), "tok", "nope"); err == nil {
		t.Fatal("expected error")
	}
}
