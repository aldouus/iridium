package googleoauth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"mail/internal/auth"
)

type Provider struct {
	cfg *oauth2.Config
}

func New(clientID, clientSecret, redirectURL string) *Provider {
	return &Provider{cfg: &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirectURL,
		Scopes:       auth.RequestedScopes,
		Endpoint:     google.Endpoint,
	}}
}

func (p *Provider) AuthURL(state, verifier string) string {
	return p.cfg.AuthCodeURL(state,
		oauth2.AccessTypeOffline,
		oauth2.S256ChallengeOption(verifier),
		oauth2.SetAuthURLParam("prompt", "consent select_account"),
	)
}

func (p *Provider) Exchange(ctx context.Context, code, verifier string) (auth.Token, auth.Profile, error) {
	tok, err := p.cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return auth.Token{}, auth.Profile{}, fmt.Errorf("token exchange: %w", err)
	}
	profile, err := fetchProfile(ctx, tok.AccessToken)
	if err != nil {
		return auth.Token{}, auth.Profile{}, err
	}
	return tokenFrom(tok), profile, nil
}

func (p *Provider) Refresh(ctx context.Context, tok auth.Token) (auth.Token, error) {
	src := p.cfg.TokenSource(ctx, &oauth2.Token{
		AccessToken:  tok.AccessToken,
		RefreshToken: tok.RefreshToken,
		Expiry:       tok.Expiry,
	})
	fresh, err := src.Token()
	if err != nil {
		return auth.Token{}, fmt.Errorf("refresh: %w", err)
	}
	if fresh.RefreshToken == "" {
		fresh.RefreshToken = tok.RefreshToken
	}
	return tokenFrom(fresh), nil
}

func tokenFrom(tok *oauth2.Token) auth.Token {
	return auth.Token{
		AccessToken:  tok.AccessToken,
		RefreshToken: tok.RefreshToken,
		Expiry:       tok.Expiry,
	}
}

func fetchProfile(ctx context.Context, accessToken string) (auth.Profile, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://openidconnect.googleapis.com/v1/userinfo", nil)
	if err != nil {
		return auth.Profile{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return auth.Profile{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return auth.Profile{}, fmt.Errorf("userinfo: %s", res.Status)
	}
	var raw struct {
		Sub     string `json:"sub"`
		Email   string `json:"email"`
		Name    string `json:"name"`
		Picture string `json:"picture"`
	}
	if err := json.NewDecoder(res.Body).Decode(&raw); err != nil {
		return auth.Profile{}, err
	}
	if raw.Email == "" {
		return auth.Profile{}, fmt.Errorf("userinfo: missing email")
	}
	return auth.Profile{
		Subject: raw.Sub,
		Email:   raw.Email,
		Name:    raw.Name,
		Picture: raw.Picture,
	}, nil
}

var _ auth.Google = (*Provider)(nil)
