package mail

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strings"
	"unicode"
)

// Alias is a Gmail send-as identity.
type Alias struct {
	Email   string
	Name    string
	Default bool
	Primary bool
}

func (a Alias) Format() string {
	if a.Email == "" {
		return a.Name
	}
	return (&mail.Address{Name: a.Name, Address: a.Email}).String()
}

// Addr is one mailbox in a header.
type Addr struct {
	Name  string
	Email string
}

func (a Addr) String() string {
	if a.Email == "" {
		return a.Name
	}
	if !strings.Contains(a.Email, "@") {
		if a.Name != "" {
			return a.Name
		}
		return a.Email
	}
	return (&mail.Address{Name: a.Name, Address: a.Email}).String()
}

func (a Addr) key() string {
	return strings.ToLower(strings.TrimSpace(a.Email))
}

// ParseList splits a header into addresses. Unparseable tokens are kept whole
// so a display name without an email still round-trips.
func ParseList(s string) []Addr {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if list, err := mail.ParseAddressList(s); err == nil {
		out := make([]Addr, 0, len(list))
		for _, a := range list {
			out = append(out, Addr{Name: a.Name, Email: a.Address})
		}
		return out
	}
	var out []Addr
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if a, err := mail.ParseAddress(p); err == nil {
			out = append(out, Addr{Name: a.Name, Email: a.Address})
			continue
		}
		out = append(out, Addr{Email: p})
	}
	return out
}

func formatAddrs(list []Addr) string {
	parts := make([]string, 0, len(list))
	for _, a := range list {
		if s := a.String(); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, ", ")
}

// Contacts returns unique mailboxes seen on threads, skipping self and names
// that are not email addresses.
func Contacts(threads []Thread, self []string) []Addr {
	mine := map[string]bool{}
	for _, s := range self {
		for _, a := range ParseList(s) {
			if k := a.key(); strings.Contains(k, "@") {
				mine[k] = true
			}
		}
		if k := strings.ToLower(strings.TrimSpace(s)); strings.Contains(k, "@") {
			mine[k] = true
		}
	}
	seen := map[string]bool{}
	var out []Addr
	add := func(s string) {
		for _, a := range ParseList(s) {
			k := a.key()
			if !strings.Contains(k, "@") || mine[k] || seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, a)
		}
	}
	for _, t := range threads {
		add(t.Sender)
		add(t.LastFrom)
		add(t.ReplyTo)
		add(t.To)
		add(t.Cc)
		add(t.LastTo)
		add(t.LastCc)
	}
	return out
}

// MatchContacts returns addresses whose name or email contains query.
func MatchContacts(have []Addr, query string, limit int) []Addr {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" || limit <= 0 {
		return nil
	}
	var out []Addr
	for _, a := range have {
		blob := strings.ToLower(a.Name + " " + a.Email)
		if strings.Contains(blob, q) {
			out = append(out, a)
			if len(out) == limit {
				break
			}
		}
	}
	return out
}

func EmailOf(s string) string {
	list := ParseList(s)
	if len(list) == 0 {
		return strings.ToLower(strings.TrimSpace(s))
	}
	return list[0].key()
}

// Reply builds To and Cc for a reply. self is the set of this account's
// addresses (primary plus send-as) and is left off reply-all.
func Reply(self []string, t Thread, all bool) (to, cc string) {
	from, replyTo, tos, ccs := t.Sender, t.ReplyTo, t.To, t.Cc
	if t.LastFrom != "" || t.LastTo != "" || t.LastCc != "" {
		if t.LastFrom != "" {
			from = t.LastFrom
		}
		replyTo = t.ReplyTo
		tos = t.LastTo
		ccs = t.LastCc
	}
	mine := map[string]bool{}
	for _, s := range self {
		for _, a := range ParseList(s) {
			if k := a.key(); k != "" {
				mine[k] = true
			}
		}
		if k := strings.ToLower(strings.TrimSpace(s)); k != "" {
			mine[k] = true
		}
	}
	target := ParseList(from)
	if len(ParseList(replyTo)) > 0 {
		target = ParseList(replyTo)
	}
	if !all {
		return formatAddrs(target), ""
	}
	if len(target) > 0 && allMine(target, mine) {
		return formatAddrs(exclude(ParseList(tos), mine, nil)), formatAddrs(exclude(ParseList(ccs), mine, nil))
	}
	seen := map[string]bool{}
	for _, a := range target {
		seen[a.key()] = true
	}
	ccAddrs := exclude(append(ParseList(tos), ParseList(ccs)...), mine, seen)
	return formatAddrs(target), formatAddrs(ccAddrs)
}

func allMine(list []Addr, mine map[string]bool) bool {
	for _, a := range list {
		if !mine[a.key()] {
			return false
		}
	}
	return true
}

func exclude(list []Addr, mine, seen map[string]bool) []Addr {
	var out []Addr
	for _, a := range list {
		k := a.key()
		if k == "" || mine[k] || (seen != nil && seen[k]) {
			continue
		}
		if seen != nil {
			seen[k] = true
		}
		out = append(out, a)
	}
	return out
}

// Subject adds Re: or Fwd: unless one is already present.
func Subject(s string, forward bool) string {
	s = strings.TrimSpace(s)
	if forward {
		if hasWordPrefix(s, "fwd:") || hasWordPrefix(s, "fw:") {
			return s
		}
		if s == "" {
			return "Fwd:"
		}
		return "Fwd: " + s
	}
	if hasWordPrefix(s, "re:") {
		return s
	}
	if s == "" {
		return "Re:"
	}
	return "Re: " + s
}

func hasWordPrefix(s, p string) bool {
	return strings.HasPrefix(strings.ToLower(s), p)
}

// BuildRaw returns an RFC 5322 message. Inline images are multipart/related;
// other files are multipart/mixed. Plain text always has an HTML alternative.
func BuildRaw(req SendReq) ([]byte, error) {
	inline, files := splitFiles(req.Attachments)
	altBody, altType, err := writeAlternative(req.Body, ApplyTracking(htmlBody(req.Body, inline), req.PixelURL, req.Links))
	if err != nil {
		return nil, err
	}
	body, ctype := altBody, altType
	if len(inline) > 0 {
		body, ctype, err = writeRelated(altBody, altType, inline)
		if err != nil {
			return nil, err
		}
	}
	if len(files) > 0 {
		body, ctype, err = writeMixed(body, ctype, files)
		if err != nil {
			return nil, err
		}
	}

	var buf bytes.Buffer
	writeHdr := func(k, v string) {
		v = cleanHeader(v)
		if v == "" {
			return
		}
		fmt.Fprintf(&buf, "%s: %s\r\n", k, v)
	}
	writeHdr("From", req.From)
	writeHdr("To", req.To)
	writeHdr("Cc", req.Cc)
	writeHdr("Bcc", req.Bcc)
	writeHdr("Subject", encodeHeader(req.Subject))
	if id := angle(req.InReplyTo); id != "" && !req.Forward {
		writeHdr("In-Reply-To", id)
		writeHdr("References", joinRefs(req.References, id))
	}
	writeHdr("MIME-Version", "1.0")
	writeHdr("Content-Type", ctype)
	buf.WriteString("\r\n")
	buf.Write(body)
	return buf.Bytes(), nil
}

func splitFiles(atts []Attachment) (inline, files []Attachment) {
	n := 0
	for _, a := range atts {
		if len(a.Data) == 0 {
			continue
		}
		if a.Mime == "" {
			a.Mime = "application/octet-stream"
		}
		if a.Filename == "" {
			a.Filename = "attachment"
		}
		if a.Inline {
			n++
			if a.CID == "" {
				a.CID = fmt.Sprintf("img%d@iridium", n)
			}
			inline = append(inline, a)
			continue
		}
		files = append(files, a)
	}
	return inline, files
}

func htmlBody(plain string, inline []Attachment) string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html><html><body><pre>")
	b.WriteString(html.EscapeString(plain))
	b.WriteString("</pre>")
	for _, a := range inline {
		if a.CID == "" {
			continue
		}
		fmt.Fprintf(&b, `<img src="cid:%s" alt="%s">`, html.EscapeString(a.CID), html.EscapeString(a.Filename))
	}
	b.WriteString("</body></html>")
	return b.String()
}

func writeAlternative(plain, htmlText string) ([]byte, string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if err := writeQP(w, "text/plain; charset=utf-8", plain); err != nil {
		return nil, "", err
	}
	if err := writeQP(w, "text/html; charset=utf-8", htmlText); err != nil {
		return nil, "", err
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "multipart/alternative; boundary=" + w.Boundary(), nil
}

func writeRelated(main []byte, mainType string, inline []Attachment) ([]byte, string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if err := writeRawPart(w, mainType, main); err != nil {
		return nil, "", err
	}
	for _, a := range inline {
		if err := writeBinary(w, a, true); err != nil {
			return nil, "", err
		}
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "multipart/related; boundary=" + w.Boundary(), nil
}

func writeMixed(main []byte, mainType string, files []Attachment) ([]byte, string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if err := writeRawPart(w, mainType, main); err != nil {
		return nil, "", err
	}
	for _, a := range files {
		if err := writeBinary(w, a, false); err != nil {
			return nil, "", err
		}
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "multipart/mixed; boundary=" + w.Boundary(), nil
}

func writeQP(w *multipart.Writer, contentType, body string) error {
	h := textproto.MIMEHeader{}
	h.Set("Content-Type", contentType)
	h.Set("Content-Transfer-Encoding", "quoted-printable")
	p, err := w.CreatePart(h)
	if err != nil {
		return err
	}
	qp := quotedprintable.NewWriter(p)
	if _, err := qp.Write([]byte(body)); err != nil {
		return err
	}
	return qp.Close()
}

func writeRawPart(w *multipart.Writer, contentType string, body []byte) error {
	h := textproto.MIMEHeader{}
	h.Set("Content-Type", contentType)
	p, err := w.CreatePart(h)
	if err != nil {
		return err
	}
	_, err = p.Write(body)
	return err
}

func writeBinary(w *multipart.Writer, a Attachment, inline bool) error {
	disp := "attachment"
	if inline {
		disp = "inline"
	}
	h := textproto.MIMEHeader{}
	h.Set("Content-Type", a.Mime)
	h.Set("Content-Transfer-Encoding", "base64")
	h.Set("Content-Disposition", mime.FormatMediaType(disp, map[string]string{"filename": a.Filename}))
	if inline && a.CID != "" {
		h.Set("Content-ID", "<"+a.CID+">")
	}
	p, err := w.CreatePart(h)
	if err != nil {
		return err
	}
	return writeBase64(p, a.Data)
}

func writeBase64(w io.Writer, data []byte) error {
	enc := base64.StdEncoding.EncodeToString(data)
	for len(enc) > 0 {
		n := 76
		if n > len(enc) {
			n = len(enc)
		}
		if _, err := io.WriteString(w, enc[:n]); err != nil {
			return err
		}
		enc = enc[n:]
		if len(enc) > 0 {
			if _, err := io.WriteString(w, "\r\n"); err != nil {
				return err
			}
		}
	}
	return nil
}

func cleanHeader(v string) string {
	v = strings.ReplaceAll(v, "\r", " ")
	v = strings.ReplaceAll(v, "\n", " ")
	return strings.Join(strings.Fields(v), " ")
}

func encodeHeader(s string) string {
	s = cleanHeader(s)
	if s == "" || isASCII(s) {
		return s
	}
	return mime.QEncoding.Encode("utf-8", s)
}

func isASCII(s string) bool {
	for _, r := range s {
		if r > unicode.MaxASCII {
			return false
		}
	}
	return true
}

func angle(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	if strings.HasPrefix(id, "<") && strings.HasSuffix(id, ">") {
		return id
	}
	return "<" + strings.Trim(id, "<>") + ">"
}

func joinRefs(existing, id string) string {
	existing = cleanHeader(existing)
	if id == "" {
		return existing
	}
	if existing == "" {
		return id
	}
	if strings.Contains(existing, id) {
		return existing
	}
	return existing + " " + id
}
