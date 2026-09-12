package gmail

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	HTTP *http.Client
	Base string
}

func New() *Client {
	return &Client{HTTP: &http.Client{Timeout: 20 * time.Second}}
}

func (c *Client) base() string {
	if c.Base != "" {
		return strings.TrimRight(c.Base, "/")
	}
	return "https://gmail.googleapis.com"
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

func (c *Client) SendRaw(ctx context.Context, accessToken, raw string) error {
	_, err := c.do(ctx, http.MethodPost, "https://gmail.googleapis.com/gmail/v1/users/me/messages/send", accessToken, map[string]string{
		"raw": encodeRaw(raw),
	})
	return err
}

func (c *Client) CreateDraft(ctx context.Context, accessToken, threadID, raw string) (string, error) {
	msg := map[string]string{"raw": encodeRaw(raw)}
	if threadID != "" {
		msg["threadId"] = threadID
	}
	body, err := c.do(ctx, http.MethodPost, "https://gmail.googleapis.com/gmail/v1/users/me/drafts", accessToken, map[string]any{
		"message": msg,
	})
	if err != nil {
		return "", err
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", fmt.Errorf("gmail: empty draft id")
	}
	return out.ID, nil
}

func (c *Client) do(ctx context.Context, method, url, accessToken string, payload any) ([]byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("gmail: %s", res.Status)
	}
	return body, nil
}

func (c *Client) get(ctx context.Context, rawURL, accessToken string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	res, err := c.http().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("gmail: %s", res.Status)
	}
	return body, nil
}

func encodeRaw(raw string) string {
	if raw == "" {
		return ""
	}
	if decoded, err := base64.RawURLEncoding.DecodeString(raw); err == nil && len(decoded) > 0 && looksMIME(string(decoded)) {
		return raw
	}
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func looksMIME(s string) bool {
	return strings.Contains(s, "\n") || strings.Contains(s, ":")
}
