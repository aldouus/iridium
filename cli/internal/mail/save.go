package mail

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// DownloadDir is ~/Downloads when that folder exists, otherwise the home directory.
func DownloadDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "."
	}
	dir := filepath.Join(home, "Downloads")
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		return dir
	}
	return home
}

// SaveAttachment writes a.Data into dir and returns the path. The name is the
// base filename, with a numeric suffix if that path is already taken.
func SaveAttachment(a Attachment, dir string) (string, error) {
	if len(a.Data) == 0 {
		return "", errors.New("attachment is empty")
	}
	if dir == "" {
		dir = DownloadDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := filepath.Base(strings.ReplaceAll(a.Filename, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == '/' || r == '\\' {
			return '_'
		}
		return r
	}, name)
	if name == "" || name == "." || name == ".." {
		name = "attachment"
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	path := filepath.Join(dir, name)
	for n := 1; n < 100; n++ {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			return path, os.WriteFile(path, a.Data, 0o644)
		}
		path = filepath.Join(dir, stem+"-"+itoa(n)+ext)
	}
	return "", errors.New("could not name attachment")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [16]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
