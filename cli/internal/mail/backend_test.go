package mail

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"iridium/internal/config"
)

func TestBackendListModifySend(t *testing.T) {
	var gotSplit, gotAuth, gotAccount, gotModify string
	var sent SendReq
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotAccount = r.Header.Get("X-Account-Id")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/mail/threads":
			gotSplit = r.URL.Query().Get("split")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"threads": []Thread{{ID: "t1", Subject: "Notes", Sender: "Ada", Split: Split(gotSplit)}},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/mail/threads/t1/modify":
			var req struct {
				Action string `json:"action"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			gotModify = req.Action
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/mail/send":
			_ = json.NewDecoder(r.Body).Decode(&sent)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	b := NewBackend(srv.URL, "sess", "mail@waites.llc")
	list, err := b.List(context.Background(), Important)
	if err != nil || len(list) != 1 || list[0].Subject != "Notes" {
		t.Fatalf("list %+v %v", list, err)
	}
	if gotSplit != "important" || gotAuth != "Bearer sess" || gotAccount != "mail@waites.llc" {
		t.Fatalf("headers split=%s auth=%s account=%s", gotSplit, gotAuth, gotAccount)
	}
	if err := b.Modify(context.Background(), "t1", ActDone); err != nil {
		t.Fatal(err)
	}
	if gotModify != "done" {
		t.Fatalf("modify %s", gotModify)
	}
	if err := b.Send(context.Background(), SendReq{ThreadID: "t1", To: "ada@x.com", Body: "ok"}); err != nil {
		t.Fatal(err)
	}
	if sent.Body != "ok" || sent.To != "ada@x.com" {
		t.Fatalf("sent %+v", sent)
	}
}

func TestLoginExchangesThroughBackend(t *testing.T) {
	t.Setenv("IRIDIUM_CONFIG_DIR", t.TempDir())
	var exchanged string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/healthz":
			_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
		case r.URL.Path == "/v1/auth/google":
			next := r.URL.Query().Get("next")
			http.Redirect(w, r, next+"?code=abc", http.StatusFound)
		case r.URL.Path == "/v1/auth/exchange":
			raw, _ := io.ReadAll(r.Body)
			exchanged = string(raw)
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "sess-1"})
		case r.URL.Path == "/v1/me":
			if r.Header.Get("Authorization") != "Bearer sess-1" {
				http.Error(w, "unauth", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"account": "a@x.com"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	prev := openURL
	openURL = func(u string) error {
		res, err := http.Get(u)
		if err != nil {
			return err
		}
		res.Body.Close()
		return nil
	}
	defer func() { openURL = prev }()

	b, err := Login(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if b.Token != "sess-1" || b.Account != "a@x.com" {
		t.Fatalf("%+v", b)
	}
	if !containsCode(exchanged, "abc") {
		t.Fatalf("exchange %s", exchanged)
	}
	sess, ok := LoadSession()
	if !ok || sess.Token != "sess-1" || config.Dir() == "" {
		t.Fatalf("session %+v %v", sess, ok)
	}
}

func containsCode(raw, code string) bool {
	var req struct {
		Code string `json:"code"`
	}
	if json.Unmarshal([]byte(raw), &req) != nil {
		q, _ := url.ParseQuery(raw)
		return q.Get("code") == code
	}
	return req.Code == code
}
