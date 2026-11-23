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
