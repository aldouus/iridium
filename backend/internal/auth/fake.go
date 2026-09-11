package auth

import (
	"context"
	"strings"
	"time"
)

type FakeGoogle struct {
	Profiles []Profile
	n        int
}

func (f *FakeGoogle) AuthURL(state, verifier string) string {
	return "https://accounts.google.com/o/oauth2/auth?state=" + state + "&code_challenge=" + verifier
}

func (f *FakeGoogle) Exchange(_ context.Context, code, _ string) (Token, Profile, error) {
	p := Profile{Email: "user@gmail.com", Name: "User"}
	if f.n < len(f.Profiles) {
		p = f.Profiles[f.n]
	}
	f.n++
	if code != "" && strings.Contains(code, "@") {
		p.Email = code
	}
	return Token{
		AccessToken:  "access-" + p.Email,
		RefreshToken: "refresh-" + p.Email,
		Expiry:       time.Now().Add(time.Hour),
	}, p, nil
}

func (f *FakeGoogle) Refresh(_ context.Context, tok Token) (Token, error) {
	tok.AccessToken = "refreshed"
	tok.Expiry = time.Now().Add(time.Hour)
	return tok, nil
}
