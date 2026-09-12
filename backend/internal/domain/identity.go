package domain

type User struct {
	ID        string `json:"id"`
	CreatedAt int64  `json:"created_at"`
}

type Session struct {
	Token     string `json:"token"`
	UserID    string `json:"user_id"`
	ExpiresAt int64  `json:"expires_at"`
}

type GoogleAccount struct {
	UserID       string   `json:"user_id"`
	Email        string   `json:"email"`
	Name         string   `json:"name"`
	Picture      string   `json:"picture,omitempty"`
	AccessToken  string   `json:"-"`
	RefreshToken string   `json:"-"`
	TokenExpiry  int64    `json:"-"`
	Scopes       []string `json:"-"`
	Position     int      `json:"position"`
}

type AuthRequest struct {
	State     string
	Verifier  string
	Intent    string
	UserID    string
	ReturnTo  string
	ExpiresAt int64
}

type ExchangeCode struct {
	Code         string
	SessionToken string
	ExpiresAt    int64
}
