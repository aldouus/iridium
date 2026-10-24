package mail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"iridium/internal/config"
)

var Scopes = []string{
	"openid", "email", "profile",
	"https://www.googleapis.com/auth/gmail.modify",
	"https://www.googleapis.com/auth/gmail.settings.basic",
	"https://www.googleapis.com/auth/calendar",
}

// ErrNeedSignIn is returned when no usable token exists or refresh is rejected.
var ErrNeedSignIn = errors.New("session expired — sign in again")

var errClosed = errors.New("signed out")

type Token struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	Expiry       time.Time `json:"expiry"`
}

func (t Token) expired() bool {
	if t.AccessToken == "" {
		return true
	}
	if t.Expiry.IsZero() {
		return t.RefreshToken != ""
	}
	return !time.Now().Add(10 * time.Second).Before(t.Expiry)
}

func (t Token) withOAuth2(tok *oauth2.Token) Token {
	out := Token{
		AccessToken:  tok.AccessToken,
		RefreshToken: tok.RefreshToken,
		Expiry:       tok.Expiry,
	}
	if out.RefreshToken == "" {
		out.RefreshToken = t.RefreshToken
	}
	return out
}

func classifyRefresh(err error) error {
	if err == nil {
		return nil
	}
	var retr *oauth2.RetrieveError
	if !errors.As(err, &retr) {
		return err
	}
	code := retr.ErrorCode
	if code == "" {
		var payload struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(retr.Body, &payload) == nil {
			code = payload.Error
		}
	}
	if code == "invalid_grant" || code == "invalid_client" {
		return fmt.Errorf("%w: %v", ErrNeedSignIn, err)
	}
	return err
}

type OAuth struct {
	ClientID     string
	ClientSecret string
	Endpoint     oauth2.Endpoint
}

func (o OAuth) config(redirect string) *oauth2.Config {
	ep := o.Endpoint
	if ep.AuthURL == "" && ep.TokenURL == "" {
		ep = google.Endpoint
	}
	return &oauth2.Config{
		ClientID:     o.ClientID,
		ClientSecret: o.ClientSecret,
		RedirectURL:  redirect,
		Scopes:       Scopes,
		Endpoint:     ep,
	}
}

func LoadToken() (Token, bool) {
	raw, err := os.ReadFile(config.TokenPath())
	if err != nil {
		return Token{}, false
	}
	var t Token
	if json.Unmarshal(raw, &t) != nil || t.AccessToken == "" {
		return Token{}, false
	}
	return t, true
}

func SaveToken(t Token) error {
	if err := config.EnsureDir(); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	path := config.TokenPath()
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	cleanup = false
	return os.Chmod(path, 0o600)
}

func ClearToken() error {
	err := os.Remove(config.TokenPath())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (o OAuth) Ensure(ctx context.Context) (Token, error) {
	t, ok := LoadToken()
	if !ok {
		return Token{}, ErrNeedSignIn
	}
	if !t.expired() {
		return t, nil
	}
	if t.RefreshToken == "" || o.ClientID == "" {
		return Token{}, ErrNeedSignIn
	}
	return o.Refresh(ctx, t)
}

func (o OAuth) Refresh(ctx context.Context, t Token) (Token, error) {
	return o.refresh(ctx, t, nil)
}

func (o OAuth) refresh(ctx context.Context, t Token, afterHTTP func() error) (Token, error) {
	if t.RefreshToken == "" {
		return Token{}, ErrNeedSignIn
	}
	src := o.config("").TokenSource(ctx, &oauth2.Token{
		AccessToken:  t.AccessToken,
		RefreshToken: t.RefreshToken,
		Expiry:       time.Now().Add(-time.Minute),
	})
	tok, err := src.Token()
	if err != nil {
		return Token{}, classifyRefresh(err)
	}
	if afterHTTP != nil {
		if err := afterHTTP(); err != nil {
			return Token{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return Token{}, err
	}
	out := t.withOAuth2(tok)
	if err := SaveToken(out); err != nil {
		return Token{}, err
	}
	return out, nil
}

func Login(ctx context.Context, clientID, secret string) (Token, error) {
	return OAuth{ClientID: clientID, ClientSecret: secret}.Login(ctx)
}

func (o OAuth) Login(ctx context.Context) (Token, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return Token{}, err
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	redirect := fmt.Sprintf("http://127.0.0.1:%d/callback", port)
	cfg := o.config(redirect)
	state := fmt.Sprintf("%d", time.Now().UnixNano())
	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("state") != state {
			http.Error(w, "state", http.StatusBadRequest)
			return
		}
		if e := r.URL.Query().Get("error"); e != "" {
			errCh <- fmt.Errorf("%s", e)
			fmt.Fprint(w, "auth failed")
			return
		}
		codeCh <- r.URL.Query().Get("code")
		fmt.Fprint(w, "signed in — return to iridium")
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Shutdown(context.Background())

	url := cfg.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", "consent select_account"))
	if err := openBrowser(url); err != nil {
		return Token{}, err
	}
	select {
	case <-ctx.Done():
		return Token{}, ctx.Err()
	case err := <-errCh:
		return Token{}, err
	case code := <-codeCh:
		tok, err := cfg.Exchange(ctx, code)
		if err != nil {
			return Token{}, err
		}
		t := Token{}.withOAuth2(tok)
		return t, SaveToken(t)
	}
}

func openBrowser(u string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u)
	case "linux":
		cmd = exec.Command("xdg-open", u)
	default:
		cmd = exec.Command("cmd", "/c", "start", u)
	}
	return cmd.Start()
}
