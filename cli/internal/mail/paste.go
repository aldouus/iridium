package mail

import (
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const maxPasteBytes = 8 << 20

// AttachmentsFromPaste turns a bracketed paste into files when the paste is a
// data URL or one or more local paths. Ordinary text returns nil.
func AttachmentsFromPaste(text string) []Attachment {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if a, ok := dataURL(text); ok {
		return []Attachment{a}
	}
	lines := strings.Split(text, "\n")
	var out []Attachment
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		a, ok := fileAttachment(ln)
		if !ok {
			return nil
		}
		out = append(out, a)
	}
	return out
}

func dataURL(s string) (Attachment, bool) {
	if !strings.HasPrefix(strings.ToLower(s), "data:") {
		return Attachment{}, false
	}
	rest := s[len("data:"):]
	semi := strings.Index(rest, ";")
	comma := strings.Index(rest, ",")
	if comma < 0 || (semi >= 0 && semi > comma) {
		return Attachment{}, false
	}
	mt := rest[:comma]
	payload := rest[comma+1:]
	if semi >= 0 && semi < comma {
		mt = rest[:semi]
		meta := strings.ToLower(rest[semi+1 : comma])
		if !strings.Contains(meta, "base64") {
			return Attachment{}, false
		}
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(payload))
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(strings.TrimSpace(payload))
	}
	if err != nil || len(raw) == 0 || len(raw) > maxPasteBytes {
		return Attachment{}, false
	}
	mt = strings.TrimSpace(mt)
	if mt == "" {
		mt = http.DetectContentType(raw)
	}
	return Attachment{
		Filename: pasteFilename(mt),
		Mime:     mt,
		Data:     raw,
		Inline:   strings.HasPrefix(mt, "image/"),
	}, true
}

func fileAttachment(path string) (Attachment, bool) {
	if strings.HasPrefix(strings.ToLower(path), "file://") {
		path = strings.TrimPrefix(path, "file://")
		path = strings.TrimPrefix(path, "localhost")
	}
	if strings.ContainsAny(path, "\r") {
		return Attachment{}, false
	}
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return Attachment{}, false
		}
		path = filepath.Join(home, path[2:])
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() || st.Size() == 0 || st.Size() > maxPasteBytes {
		return Attachment{}, false
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return Attachment{}, false
	}
	mt := mimeByPath(path, b)
	return Attachment{
		Filename: filepath.Base(path),
		Mime:     mt,
		Data:     b,
		Inline:   strings.HasPrefix(mt, "image/"),
	}, true
}

func mimeByPath(path string, b []byte) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".txt":
		return "text/plain"
	case ".pdf":
		return "application/pdf"
	}
	if mt := http.DetectContentType(b); mt != "" && mt != "application/octet-stream" {
		return mt
	}
	return "application/octet-stream"
}

func pasteFilename(mt string) string {
	switch {
	case strings.Contains(mt, "jpeg"):
		return "pasted.jpg"
	case strings.Contains(mt, "gif"):
		return "pasted.gif"
	case strings.Contains(mt, "webp"):
		return "pasted.webp"
	case strings.Contains(mt, "png"):
		return "pasted.png"
	default:
		return "pasted"
	}
}
