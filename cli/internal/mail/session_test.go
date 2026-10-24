package mail

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"iridium/internal/config"
)

type modifyCall struct {
	id     string
	path   string
	auth   string
	add    []string
	remove []string
}

func TestGmailUndoReversesLastAction(t *testing.T) {
	var calls []modifyCall
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			io.WriteString(w, `{"id":"t1","messages":[{"labelIds":["INBOX","UNREAD"],"payload":{"headers":[]}}]}`)
			return
		}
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
			path:   r.URL.Path,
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

	if err := g.Undo(ctx); !errors.Is(err, ErrNothingToUndo) {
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
	if err := g.Undo(ctx); !errors.Is(err, ErrNothingToUndo) {
		t.Fatalf("third undo: %v", err)
	}
	if len(calls) != 4 {
		t.Fatalf("third undo wrote: %+v", calls)
	}
}

func TestGmailUndoFailedKeepsStack(t *testing.T) {
	var posts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			io.WriteString(w, `{"id":"t1","messages":[{"labelIds":["UNREAD"],"payload":{"headers":[]}}]}`)
			return
		}
		posts++
		if posts == 1 {
			io.WriteString(w, `{}`)
			return
		}
		http.Error(w, "no", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	g := NewGmail("tok")
	g.Base = srv.URL
	g.HTTP = srv.Client()
	ctx := context.Background()
	if err := g.Modify(ctx, "t1", ActRead); err != nil {
		t.Fatal(err)
	}
	if err := g.Undo(ctx); err == nil || errors.Is(err, ErrNothingToUndo) {
		t.Fatalf("failed undo: %v", err)
	}
	if err := g.Undo(ctx); err == nil {
		t.Fatal("second undo should still fail")
	}
	if posts != 3 {
		t.Fatalf("posts %d", posts)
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

	if err := SaveToken(Token{AccessToken: "old", RefreshToken: "refresh-me"}); err != nil {
		t.Fatal(err)
	}
	tok, err = o.Ensure(context.Background())
	if err != nil || tok.AccessToken != "new-access" || tokenHits != 2 {
		t.Fatalf("zero expiry: %+v hits=%d err=%v", tok, tokenHits, err)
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

func TestRefreshClassifiesErrors(t *testing.T) {
	t.Setenv("IRIDIUM_CONFIG_DIR", t.TempDir())
	if err := SaveToken(Token{AccessToken: "old", RefreshToken: "rt", Expiry: time.Now().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream blew up", http.StatusBadGateway)
	}))
	t.Cleanup(bad.Close)
	o := OAuth{ClientID: "cid", ClientSecret: "sec", Endpoint: oauth2.Endpoint{TokenURL: bad.URL}}
	_, err := o.Ensure(context.Background())
	if err == nil || errors.Is(err, ErrNeedSignIn) {
		t.Fatalf("502 classified as sign-in: %v", err)
	}

	o.Endpoint.TokenURL = "http://127.0.0.1:1/token"
	_, err = o.Ensure(context.Background())
	if err == nil || errors.Is(err, ErrNeedSignIn) {
		t.Fatalf("network classified as sign-in: %v", err)
	}
}

func TestClearToken(t *testing.T) {
	t.Setenv("IRIDIUM_CONFIG_DIR", t.TempDir())
	if err := SaveToken(Token{AccessToken: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(config.TokenPath(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SaveToken(Token{AccessToken: "y"}); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(config.TokenPath())
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v %v", st, err)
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
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			io.WriteString(w, `{"id":"t1","messages":[{"labelIds":["INBOX"],"payload":{"headers":[]}}]}`)
			return
		}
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

func TestRefreshDoesNotSaveAfterClose(t *testing.T) {
	t.Setenv("IRIDIUM_CONFIG_DIR", t.TempDir())
	started := make(chan struct{})
	release := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-started:
		default:
			close(started)
		}
		<-release
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"access_token":"resurrected","expires_in":3600,"token_type":"Bearer"}`)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	o := OAuth{ClientID: "cid", ClientSecret: "sec", Endpoint: oauth2.Endpoint{TokenURL: srv.URL + "/token"}}
	g := NewGmail("old")
	g.Base = srv.URL
	g.HTTP = srv.Client()
	g.Attach(o, Token{AccessToken: "old", RefreshToken: "refresh-me", Expiry: time.Now().Add(-time.Minute)})
	errc := make(chan error, 1)
	go func() { errc <- g.Modify(context.Background(), "t1", ActRead) }()
	<-started
	g.Close()
	if err := ClearToken(); err != nil {
		t.Fatal(err)
	}
	close(release)
	<-errc
	if _, ok := LoadToken(); ok {
		raw, _ := os.ReadFile(config.TokenPath())
		t.Fatalf("token.json rewritten after Close: %s", raw)
	}
	if g.Token != "" {
		t.Fatalf("token still in memory %q", g.Token)
	}
}

func TestGmailMuteAndTrash(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			io.WriteString(w, `{"id":"t1","messages":[{"labelIds":["INBOX"],"payload":{"headers":[]}}]}`)
			return
		}
		paths = append(paths, r.URL.Path)
		io.WriteString(w, `{}`)
	}))
	t.Cleanup(srv.Close)
	g := NewGmail("tok")
	g.Base = srv.URL
	g.HTTP = srv.Client()
	ctx := context.Background()
	if err := g.Modify(ctx, "t1", ActMute); err == nil {
		t.Fatal("mute should error")
	}
	if !errors.Is(g.Undo(ctx), ErrNothingToUndo) {
		t.Fatal("mute stacked")
	}
	if err := g.Modify(ctx, "t1", ActTrash); err != nil {
		t.Fatal(err)
	}
	if err := g.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 || !strings.HasSuffix(paths[0], "/trash") || !strings.HasSuffix(paths[1], "/untrash") {
		t.Fatalf("paths %v", paths)
	}
}

func TestGmailModifyAllOneFrame(t *testing.T) {
	var posts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			io.WriteString(w, `{"id":"x","messages":[{"labelIds":["UNREAD"],"payload":{"headers":[]}}]}`)
			return
		}
		posts++
		io.WriteString(w, `{}`)
	}))
	t.Cleanup(srv.Close)
	g := NewGmail("tok")
	g.Base = srv.URL
	g.HTTP = srv.Client()
	ctx := context.Background()
	if err := g.ModifyAll(ctx, []string{"a", "b"}, ActRead); err != nil {
		t.Fatal(err)
	}
	if err := g.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if posts != 4 {
		t.Fatalf("posts %d", posts)
	}
	if !errors.Is(g.Undo(ctx), ErrNothingToUndo) {
		t.Fatal("expected empty after one frame")
	}
}

func TestGmail401RefreshesOnce(t *testing.T) {
	t.Setenv("IRIDIUM_CONFIG_DIR", t.TempDir())
	var tokenHits, posts int
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		tokenHits++
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"access_token":"new-access","expires_in":3600,"token_type":"Bearer"}`)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			io.WriteString(w, `{"id":"t1","messages":[{"labelIds":["UNREAD"],"payload":{"headers":[]}}]}`)
			return
		}
		posts++
		if r.Header.Get("Authorization") != "Bearer new-access" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		io.WriteString(w, `{}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	o := OAuth{ClientID: "cid", ClientSecret: "sec", Endpoint: oauth2.Endpoint{TokenURL: srv.URL + "/token"}}
	g := NewGmail("old")
	g.Base = srv.URL
	g.HTTP = srv.Client()
	g.Attach(o, Token{AccessToken: "old", RefreshToken: "refresh-me", Expiry: time.Now().Add(time.Hour)})
	if err := g.Modify(context.Background(), "t1", ActRead); err != nil {
		t.Fatal(err)
	}
	if tokenHits != 1 || posts != 2 {
		t.Fatalf("tokenHits=%d posts=%d", tokenHits, posts)
	}
}

func TestGmailConcurrentRefresh(t *testing.T) {
	t.Setenv("IRIDIUM_CONFIG_DIR", t.TempDir())
	var tokenHits int
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		tokenHits++
		n := tokenHits
		mu.Unlock()
		if n > 1 {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"access_token":"new-1","refresh_token":"rt2","expires_in":3600,"token_type":"Bearer"}`)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	o := OAuth{ClientID: "cid", ClientSecret: "sec", Endpoint: oauth2.Endpoint{TokenURL: srv.URL + "/token"}}
	g := NewGmail("old")
	g.Base = srv.URL
	g.HTTP = srv.Client()
	g.Attach(o, Token{AccessToken: "old", RefreshToken: "rt1", Expiry: time.Now().Add(-time.Minute)})
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- g.Modify(context.Background(), "t1", ActRead)
		}()
	}
	wg.Wait()
	close(errs)
	var signin int
	for err := range errs {
		if errors.Is(err, ErrNeedSignIn) {
			signin++
		} else if err != nil {
			t.Fatal(err)
		}
	}
	if signin != 0 || tokenHits != 1 {
		t.Fatalf("signin=%d hits=%d", signin, tokenHits)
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
