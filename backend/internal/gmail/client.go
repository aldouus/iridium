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
}

func New() *Client {
	return &Client{HTTP: &http.Client{Timeout: 20 * time.Second}}
}

func (c *Client) SendRaw(ctx context.Context, accessToken, raw, threadID string) error {
	body := map[string]string{"raw": encodeRaw(raw)}
	if threadID != "" && threadID != "new" {
		body["threadId"] = threadID
	}
	_, err := c.do(ctx, http.MethodPost, "https://gmail.googleapis.com/gmail/v1/users/me/messages/send", accessToken, body)
	return err
}

func (c *Client) Watch(ctx context.Context, accessToken, topic string) error {
	if topic == "" {
		return fmt.Errorf("gmail: pubsub topic required")
	}
	_, err := c.do(ctx, http.MethodPost, "https://gmail.googleapis.com/gmail/v1/users/me/watch", accessToken, map[string]string{
		"topicName": topic,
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
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	res, err := httpClient.Do(req)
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
