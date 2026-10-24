package mail

import (
	"encoding/json"
	"os"
	"path/filepath"

	"iridium/internal/config"
)

type Profile struct {
	Email string `json:"email"`
	path  string
}

func NewProfile(dir string) *Profile {
	if dir == "" {
		dir = config.Dir()
	}
	p := &Profile{path: filepath.Join(dir, "profile.json")}
	raw, err := os.ReadFile(p.path)
	if err == nil {
		_ = json.Unmarshal(raw, p)
	}
	return p
}

func (p *Profile) SetEmail(email string) error {
	p.Email = email
	if p.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p.path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(struct {
		Email string `json:"email"`
	}{Email: p.Email}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p.path, raw, 0o600)
}
