package auth

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"mail/internal/domain"
	"mail/internal/secret"
	"mail/internal/store"
)

const (
	IntentLogin = "login"
	IntentAdd   = "add"

	sessionTTL  = 30 * 24 * time.Hour
	authTTL     = 10 * time.Minute
	exchangeTTL = 2 * time.Minute
)

type Service struct {
	Store  store.Identity
	Google Google
	AppURL string
	Box    *secret.Box
}

func New(st store.Identity, google Google, appURL string) *Service {
	return &Service{Store: st, Google: google, AppURL: appURL}
}

func (s *Service) Start(intent, userID string) (string, error) {
	return s.StartAt(intent, userID, "")
}

func (s *Service) StartAt(intent, userID, returnTo string) (string, error) {
	if s.Google == nil {
		return "", fmt.Errorf("google oauth is not configured")
	}
	if intent == "" {
		intent = IntentLogin
	}
	if intent != IntentLogin && intent != IntentAdd {
		return "", fmt.Errorf("unknown intent")
	}
	if intent == IntentAdd && userID == "" {
		return "", fmt.Errorf("sign in before adding an account")
	}
	next, err := parseReturnTo(returnTo)
	if err != nil {
		return "", err
	}
	req := domain.AuthRequest{
		State:     domain.NewID(),
		Verifier:  oauth2.GenerateVerifier(),
		Intent:    intent,
		UserID:    userID,
		ReturnTo:  next,
		ExpiresAt: time.Now().Add(authTTL).Unix(),
	}
	s.Store.PutAuthRequest(req)
	return s.Google.AuthURL(req.State, req.Verifier), nil
}

func (s *Service) Finish(ctx context.Context, state, code string) (domain.Session, domain.User, error) {
	sess, user, _, err := s.FinishAt(ctx, state, code)
	return sess, user, err
}

func (s *Service) FinishAt(ctx context.Context, state, code string) (domain.Session, domain.User, string, error) {
	if s.Google == nil {
		return domain.Session{}, domain.User{}, "", fmt.Errorf("google oauth is not configured")
	}
	if state == "" || code == "" {
		return domain.Session{}, domain.User{}, "", fmt.Errorf("invalid or expired oauth state")
	}
	req, ok := s.Store.TakeAuthRequest(state)
	if !ok || req.ExpiresAt < time.Now().Unix() {
		return domain.Session{}, domain.User{}, "", fmt.Errorf("invalid or expired oauth state")
	}
	tok, profile, err := s.Google.Exchange(ctx, code, req.Verifier)
	if err != nil {
		return domain.Session{}, domain.User{}, req.ReturnTo, err
	}
	email := normalizeEmail(profile.Email)

	user, err := s.resolveUser(req, email)
	if err != nil {
		return domain.Session{}, domain.User{}, req.ReturnTo, err
	}

	s.upsertAccount(user.ID, profile, tok)
	sess := s.Store.PutSession(domain.Session{
		Token:     domain.NewID(),
		UserID:    user.ID,
		ExpiresAt: time.Now().Add(sessionTTL).Unix(),
	})
	return sess, user, req.ReturnTo, nil
}

func (s *Service) ConsumeReturnTo(state string) string {
	req, ok := s.Store.TakeAuthRequest(state)
	if !ok {
		return ""
	}
	return req.ReturnTo
}

func (s *Service) resolveUser(req domain.AuthRequest, email string) (domain.User, error) {
	existing, ok := s.Store.GetAccount(email)
	switch req.Intent {
	case IntentAdd:
		if req.UserID == "" {
			return domain.User{}, fmt.Errorf("sign in before adding an account")
		}
		if ok && existing.UserID != req.UserID {
			return domain.User{}, fmt.Errorf("account %s is already connected to another user", email)
		}
		u, found := s.Store.GetUser(req.UserID)
		if !found {
			return domain.User{}, fmt.Errorf("user not found")
		}
		return u, nil
	default:
		if ok {
			u, found := s.Store.GetUser(existing.UserID)
			if found {
				return u, nil
			}
		}
		return s.Store.PutUser(domain.User{
			ID:        domain.NewID(),
			CreatedAt: time.Now().UnixMilli(),
		}), nil
	}
}

func (s *Service) upsertAccount(userID string, profile Profile, tok Token) domain.GoogleAccount {
	email := normalizeEmail(profile.Email)
	acc, ok := s.Store.GetAccountForUser(userID, email)
	if !ok {
		acc = domain.GoogleAccount{
			UserID:   userID,
			Email:    email,
			Position: len(s.Store.ListAccounts(userID)),
		}
	}
	acc.Name = profile.Name
	acc.Picture = profile.Picture
	acc.AccessToken = s.seal(tok.AccessToken)
	if tok.RefreshToken != "" {
		acc.RefreshToken = s.seal(tok.RefreshToken)
	}
	if !tok.Expiry.IsZero() {
		acc.TokenExpiry = tok.Expiry.Unix()
	}
	acc.Scopes = append([]string(nil), RequestedScopes...)
	return s.Store.PutAccount(acc)
}

func (s *Service) Session(token string) (domain.Session, bool) {
	sess, ok := s.Store.GetSession(token)
	if !ok {
		return domain.Session{}, false
	}
	if sess.ExpiresAt > 0 && sess.ExpiresAt < time.Now().Unix() {
		s.Store.DeleteSession(token)
		return domain.Session{}, false
	}
	return sess, true
}

func (s *Service) IssueExchange(sessionToken string) string {
	code := domain.NewID()
	s.Store.PutExchange(domain.ExchangeCode{
		Code:         code,
		SessionToken: sessionToken,
		ExpiresAt:    time.Now().Add(exchangeTTL).Unix(),
	})
	return code
}

func (s *Service) RedeemExchange(code string) (domain.Session, bool) {
	c, ok := s.Store.TakeExchange(code)
	if !ok || (c.ExpiresAt > 0 && c.ExpiresAt < time.Now().Unix()) {
		return domain.Session{}, false
	}
	return s.Session(c.SessionToken)
}

func (s *Service) Logout(token string) {
	s.Store.DeleteSession(token)
}

func (s *Service) Accounts(userID string) []domain.GoogleAccount {
	return s.Store.ListAccounts(userID)
}

func (s *Service) Owns(userID, email string) bool {
	_, ok := s.Store.GetAccountForUser(userID, normalizeEmail(email))
	return ok
}

func (s *Service) DefaultAccount(userID string) (domain.GoogleAccount, bool) {
	list := s.Store.ListAccounts(userID)
	if len(list) == 0 {
		return domain.GoogleAccount{}, false
	}
	return list[0], true
}

func (s *Service) Disconnect(userID, email string) bool {
	return s.Store.DeleteAccount(userID, normalizeEmail(email))
}

func (s *Service) Reorder(userID string, emails []string) error {
	if len(emails) == 0 {
		return fmt.Errorf("emails required")
	}
	norm := make([]string, len(emails))
	for i, e := range emails {
		norm[i] = normalizeEmail(e)
		if !s.Owns(userID, norm[i]) {
			return fmt.Errorf("unknown account %s", e)
		}
	}
	return s.Store.ReorderAccounts(userID, norm)
}

func (s *Service) Token(ctx context.Context, userID, email string) (Token, error) {
	if s.Google == nil {
		return Token{}, fmt.Errorf("google oauth is not configured")
	}
	acc, ok := s.Store.GetAccountForUser(userID, normalizeEmail(email))
	if !ok {
		return Token{}, fmt.Errorf("account not found")
	}
	access, err := s.open(acc.AccessToken)
	if err != nil {
		return Token{}, err
	}
	refresh, err := s.open(acc.RefreshToken)
	if err != nil {
		return Token{}, err
	}
	fresh, err := s.Google.Refresh(ctx, Token{
		AccessToken:  access,
		RefreshToken: refresh,
		Expiry:       time.Unix(acc.TokenExpiry, 0),
	})
	if err != nil {
		return Token{}, err
	}
	acc.AccessToken = s.seal(fresh.AccessToken)
	if fresh.RefreshToken != "" {
		acc.RefreshToken = s.seal(fresh.RefreshToken)
	}
	if !fresh.Expiry.IsZero() {
		acc.TokenExpiry = fresh.Expiry.Unix()
	}
	s.Store.PutAccount(acc)
	return fresh, nil
}

func (s *Service) RedirectURL(exchangeCode, returnTo string) string {
	return s.appQuery(returnTo, "code", exchangeCode)
}

func (s *Service) ErrorRedirect(msg, returnTo string) string {
	return s.appQuery(returnTo, "error", msg)
}

func (s *Service) appQuery(returnTo, key, value string) string {
	base := s.AppURL
	if returnTo != "" {
		base = returnTo
	}
	if base == "" {
		base = "/"
	}
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	q := u.Query()
	q.Set(key, value)
	u.RawQuery = q.Encode()
	return u.String()
}

func parseReturnTo(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid return url")
	}
	if u.Scheme != "http" || u.User != nil || u.Fragment != "" {
		return "", fmt.Errorf("return url must be http loopback")
	}
	host := u.Hostname()
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return "", fmt.Errorf("return url must be loopback")
	}
	if u.Path == "" {
		u.Path = "/"
	}
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func (s *Service) seal(plain string) string {
	if s.Box == nil {
		return plain
	}
	return s.Box.Seal(plain)
}

func (s *Service) open(value string) (string, error) {
	if s.Box == nil {
		return value, nil
	}
	return s.Box.Open(value)
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
