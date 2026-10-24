package mail

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

type modifyCall struct {
	id     string
	auth   string
	add    []string
	remove []string
}

func TestGmailUndoReversesLastAction(t *testing.T) {
	var calls []modifyCall
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/modify") {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.Error(w, "no", http.StatusNotFound)
			return
		}
		var body struct {
			Add    []string `json:"addLabelIds"`
			Remove []string `json:"removeLabelIds"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("body: %v", err)
		}
		calls = append(calls, modifyCall{
			id:     threadID(r.URL.Path),
			auth:   r.Header.Get("Authorization"),
			add:    body.Add,
			remove: body.Remove,
		})
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, `{}`)
	}))
	t.Cleanup(srv.Close)

	g := NewGmail("test-token")
	g.Base = srv.URL
	g.HTTP = srv.Client()
	ctx := context.Background()

	if err := g.Undo(ctx); err == nil || err.Error() != "nothing to undo" {
		t.Fatalf("empty undo: %v", err)
	}
	if err := g.Modify(ctx, "t1", ActDone); err != nil {
		t.Fatal(err)
	}
	if err := g.Modify(ctx, "t1", ActRead); err != nil {
		t.Fatal(err)
	}
	if err := g.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 3 {
		t.Fatalf("calls %d %+v", len(calls), calls)
	}
	if calls[2].id != "t1" || calls[2].auth != "Bearer test-token" || !hasAll(calls[2].add, "UNREAD") || len(calls[2].remove) != 0 {
		t.Fatalf("undo read: %+v", calls[2])
	}
	if err := g.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 4 {
		t.Fatalf("calls %d %+v", len(calls), calls)
	}
	if !hasAll(calls[3].add, "INBOX", "UNREAD") {
		t.Fatalf("undo done: %+v", calls[3])
	}
}

func TestEnsureRefreshesExpiredToken(t *testing.T) {
	t.Setenv("IRIDIUM_CONFIG_DIR", t.TempDir())
	var tokenHits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/token" {
			http.Error(w, "no", http.StatusNotFound)
			return
		}
		tokenHits++
		if err := r.ParseForm(); err != nil {
			t.Errorf("form: %v", err)
		}
		if r.Form.Get("grant_type") != "refresh_token" || r.Form.Get("refresh_token") != "refresh-me" {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"access_token":"new-access","expires_in":3600,"token_type":"Bearer"}`)
	}))
	t.Cleanup(srv.Close)

	o := OAuth{
		ClientID:     "cid",
		ClientSecret: "sec",
		Endpoint:     oauth2.Endpoint{TokenURL: srv.URL + "/token"},
	}
	if err := SaveToken(Token{AccessToken: "old", RefreshToken: "refresh-me", Expiry: time.Now().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	tok, err := o.Ensure(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken != "new-access" || tok.RefreshToken != "refresh-me" {
		t.Fatalf("%+v", tok)
	}
	loaded, ok := LoadToken()
	if !ok || loaded.AccessToken != "new-access" || loaded.RefreshToken != "refresh-me" {
		t.Fatalf("persisted %+v %v", loaded, ok)
	}
	if tokenHits != 1 {
		t.Fatalf("hits %d", tokenHits)
	}

	if err := SaveToken(Token{AccessToken: "fresh", RefreshToken: "refresh-me", Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	tok, err = o.Ensure(context.Background())
	if err != nil || tok.AccessToken != "fresh" || tokenHits != 1 {
		t.Fatalf("valid token: %+v hits=%d err=%v", tok, tokenHits, err)
	}
}

func TestEnsureRefreshFailure(t *testing.T) {
	t.Setenv("IRIDIUM_CONFIG_DIR", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
	}))
	t.Cleanup(srv.Close)
	o := OAuth{
		ClientID:     "cid",
		ClientSecret: "sec",
		Endpoint:     oauth2.Endpoint{TokenURL: srv.URL},
	}
	if err := SaveToken(Token{AccessToken: "old", RefreshToken: "bad", Expiry: time.Now().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	_, err := o.Ensure(context.Background())
	if !errors.Is(err, ErrNeedSignIn) {
		t.Fatalf("%v", err)
	}
}

func TestClearToken(t *testing.T) {
	t.Setenv("IRIDIUM_CONFIG_DIR", t.TempDir())
	if err := SaveToken(Token{AccessToken: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := ClearToken(); err != nil {
		t.Fatal(err)
	}
	if _, ok := LoadToken(); ok {
		t.Fatal("token still present")
	}
	if err := ClearToken(); err != nil {
		t.Fatal(err)
	}
}

func TestGmailModifyRefreshesExpiredAccess(t *testing.T) {
	t.Setenv("IRIDIUM_CONFIG_DIR", t.TempDir())
	var auth []string
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("refresh_token") != "refresh-me" {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"access_token":"new-access","expires_in":3600,"token_type":"Bearer"}`)
	})
	mux.HandleFunc("/users/me/threads/t1/modify", func(w http.ResponseWriter, r *http.Request) {
		auth = append(auth, r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, `{}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	o := OAuth{
		ClientID:     "cid",
		ClientSecret: "sec",
		Endpoint:     oauth2.Endpoint{TokenURL: srv.URL + "/token"},
	}
	g := NewGmail("old")
	g.Base = srv.URL
	g.HTTP = srv.Client()
	g.Attach(o, Token{AccessToken: "old", RefreshToken: "refresh-me", Expiry: time.Now().Add(-time.Minute)})
	if err := g.Modify(context.Background(), "t1", ActDone); err != nil {
		t.Fatal(err)
	}
	if len(auth) != 1 || auth[0] != "Bearer new-access" {
		t.Fatalf("auth %v", auth)
	}
	loaded, ok := LoadToken()
	if !ok || loaded.AccessToken != "new-access" {
		t.Fatalf("persisted %+v %v", loaded, ok)
	}
}

func threadID(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) >= 4 && parts[0] == "users" && parts[1] == "me" && parts[2] == "threads" {
		return parts[3]
	}
	return ""
}

func hasAll(got []string, want ...string) bool {
	set := map[string]bool{}
	for _, s := range got {
		set[s] = true
	}
	for _, s := range want {
		if !set[s] {
			return false
		}
	}
	return true
}
