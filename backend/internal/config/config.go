package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Addr               string
	DB                 string
	DataKey            string
	PubSubToken        string
	PubSubTopic        string
	PubSubOpen         bool
	AllowAnyOrigin     bool
	AllowedOrigins     []string
	GoogleClientID     string
	GoogleClientSecret string
	OAuthRedirect      string
	AppOrigin          string
}

func FromEnv() Config {
	app := env("MAIL_APP_ORIGIN", "http://localhost:5173")
	return Config{
		Addr:               env("MAIL_ADDR", ":8081"),
		DB:                 env("MAIL_DB", "mail.db"),
		DataKey:            env("MAIL_DATA_KEY", ""),
		PubSubToken:        env("MAIL_PUBSUB_TOKEN", ""),
		PubSubTopic:        env("MAIL_PUBSUB_TOPIC", ""),
		PubSubOpen:         envBool("MAIL_PUBSUB_OPEN", false),
		AllowAnyOrigin:     envBool("MAIL_ALLOW_ANY_ORIGIN", false),
		AllowedOrigins:     origins(app),
		GoogleClientID:     env("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret: env("GOOGLE_CLIENT_SECRET", ""),
		OAuthRedirect:      env("MAIL_OAUTH_REDIRECT", "http://localhost:8081/v1/auth/google/callback"),
		AppOrigin:          app,
	}
}

func (c Config) CookieSecure() bool {
	return strings.HasPrefix(c.AppOrigin, "https://")
}

func origins(app string) []string {
	out := make([]string, 0, 4)
	seen := map[string]bool{}
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		out = append(out, v)
	}
	add(app)
	for _, p := range strings.Split(os.Getenv("MAIL_ALLOWED_ORIGINS"), ",") {
		add(p)
	}
	return out
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}
