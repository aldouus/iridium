package auth

import (
	"context"
	"time"
)

type Token struct {
	AccessToken  string
	RefreshToken string
	Expiry       time.Time
}

type Profile struct {
	Subject string
	Email   string
	Name    string
	Picture string
}

// Google is the OAuth seam. The real adapter talks to Google; tests use FakeGoogle.
type Google interface {
	AuthURL(state, verifier string) string
	Exchange(ctx context.Context, code, verifier string) (Token, Profile, error)
	Refresh(ctx context.Context, tok Token) (Token, error)
}
