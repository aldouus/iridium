package session

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"iridium/internal/config"
)

func TestLoginKeepsOnlyTheSession(t *testing.T) {
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/v1/auth/google", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, r.URL.Query().Get("redirect")+"?code=one-time", http.StatusFound)
	})
	mux.HandleFunc("/v1/auth/exchange", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Code string `json:"code"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Code != "one-time" {
			http.Error(w, "bad code", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"token": "sess-1"})
	})
	mux.HandleFunc("/v1/me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sess-1" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"account": "a@x.com",
			"accounts": []map[string]string{
				{"email": "a@x.com"},
			},
		})
	})
	mux.HandleFunc("/v1/token", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "access-1",
			"expires_at":   time.Now().Add(time.Hour).Unix(),
		})
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	t.Setenv("IRIDIUM_CONFIG_DIR", t.TempDir())
	orig := openBrowser
	openBrowser = func(u string) error {
		res, err := http.Get(u)
		if res != nil {
			res.Body.Close()
		}
		return err
	}
	defer func() { openBrowser = orig }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, err := Login(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if s.Token != "sess-1" || s.Account != "a@x.com" {
		t.Fatalf("%+v", s)
	}
	raw, err := os.ReadFile(config.SessionPath())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "refresh") || strings.Contains(string(raw), "access-1") {
		t.Fatalf("session file holds a google token: %s", raw)
	}
	access, err := s.Access(ctx)
	if err != nil || access != "access-1" {
		t.Fatalf("access %s %v", access, err)
	}
}

func TestScheduleSnippetAndTrack(t *testing.T) {
	var got map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/outbox", func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		w.WriteHeader(http.StatusCreated)
	})
	mux.HandleFunc("/v1/snippets", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_ = json.NewEncoder(w).Encode(map[string]any{"snippets": []map[string]string{{"id": "1", "name": "thanks", "body_html": "<p>Thanks</p>"}}})
			return
		}
		w.WriteHeader(http.StatusCreated)
	})
	mux.HandleFunc("/v1/opens/tokens", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Target string `json:"target_url"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_ = json.NewEncoder(w).Encode(map[string]string{"pixel_path": "/o/p", "link_path": "/c/c"})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s := &Session{Backend: srv.URL, Token: "sess", Account: "a@x.com"}
	at := time.Unix(1_900_000_000, 0)
	if err := s.Schedule(context.Background(), "thr", at, []byte("Subject: hi\r\n\r\nbody")); err != nil {
		t.Fatal(err)
	}
	if got["thread_id"] != "thr" || got["raw"] == "" || int64(got["send_at"].(float64)) != at.Unix() {
		t.Fatalf("%v", got)
	}
	sn, err := s.Snippets(context.Background())
	if err != nil || len(sn) != 1 || sn[0].Name != "thanks" || sn[0].Body != "<p>Thanks</p>" {
		t.Fatalf("%v %+v", err, sn)
	}
	pixel, link, err := s.Track(context.Background(), "m", "thr", "b@x.com", "https://ex.test")
	if err != nil || pixel != srv.URL+"/o/p" || link != srv.URL+"/c/c" {
		t.Fatalf("%s %s %v", pixel, link, err)
	}
}

func TestForgetAccessRefetchesForTheCurrentAccount(t *testing.T) {
	var account string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		account = r.Header.Get("X-Account-Id")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "fresh",
			"expires_at":   time.Now().Add(time.Hour).Unix(),
		})
	}))
	defer srv.Close()
	s := &Session{Backend: srv.URL, Token: "sess", Account: "b@x.com"}
	s.access = "stale"
	s.exp = time.Now().Add(time.Hour)
	s.ForgetAccess()
	got, err := s.Access(context.Background())
	if err != nil || got != "fresh" || account != "b@x.com" {
		t.Fatalf("got %s account %s err %v", got, account, err)
	}
}

func TestWakeSendsSessionInHeader(t *testing.T) {
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	var header, query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header = r.Header.Get("Authorization")
		query = r.URL.RawQuery
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.WriteJSON(map[string]string{"type": "mail.history", "account_id": "a@x.com"})
	}))
	defer srv.Close()

	s := &Session{Backend: srv.URL, Token: "sess-secret"}
	wake, err := s.readOne(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if header != "Bearer sess-secret" {
		t.Fatalf("header %q", header)
	}
	if strings.Contains(query, "sess-secret") || strings.Contains(query, "token=") {
		t.Fatalf("query %q", query)
	}
	if wake.Account != "a@x.com" {
		t.Fatalf("%+v", wake)
	}
}
