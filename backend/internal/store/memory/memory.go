package memory

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"mail/internal/domain"
	"mail/internal/store"
)

type Memory struct {
	mu        sync.RWMutex
	reminders map[string]domain.Reminder
	snippets  map[string]domain.Snippet
	drafts    map[string]domain.AutoDraft
	profiles  map[string]domain.Personalization
	opens     []domain.Open
	tokens    map[string]domain.OpenToken
	outbox    map[string]domain.OutboxItem
	users     map[string]domain.User
	sessions  map[string]domain.Session
	auths     map[string]domain.AuthRequest
	accounts  map[string]domain.GoogleAccount
	exchanges map[string]domain.ExchangeCode
}

func New() *Memory {
	return &Memory{
		reminders: make(map[string]domain.Reminder),
		snippets:  make(map[string]domain.Snippet),
		drafts:    make(map[string]domain.AutoDraft),
		profiles:  make(map[string]domain.Personalization),
		tokens:    make(map[string]domain.OpenToken),
		outbox:    make(map[string]domain.OutboxItem),
		users:     make(map[string]domain.User),
		sessions:  make(map[string]domain.Session),
		auths:     make(map[string]domain.AuthRequest),
		accounts:  make(map[string]domain.GoogleAccount),
		exchanges: make(map[string]domain.ExchangeCode),
	}
}

var _ store.Store = (*Memory)(nil)

func key(accountID, id string) string { return accountID + "/" + id }

func (m *Memory) PutUser(u domain.User) domain.User {
	m.mu.Lock()
	defer m.mu.Unlock()
	if u.ID == "" {
		u.ID = domain.NewID()
	}
	m.users[u.ID] = u
	return u
}

func (m *Memory) GetUser(id string) (domain.User, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.users[id]
	return u, ok
}

func (m *Memory) PutSession(s domain.Session) domain.Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s.Token == "" {
		s.Token = domain.NewID()
	}
	m.sessions[s.Token] = s
	return s
}

func (m *Memory) GetSession(token string) (domain.Session, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.sessions[token]
	return s, ok
}

func (m *Memory) DeleteSession(token string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sessions[token]; !ok {
		return false
	}
	delete(m.sessions, token)
	return true
}

func (m *Memory) PutAuthRequest(r domain.AuthRequest) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.auths[r.State] = r
}

func (m *Memory) TakeAuthRequest(state string) (domain.AuthRequest, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.auths[state]
	if ok {
		delete(m.auths, state)
	}
	return r, ok
}

func (m *Memory) ListAccounts(userID string) []domain.GoogleAccount {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.GoogleAccount, 0)
	for _, a := range m.accounts {
		if a.UserID == userID {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Position < out[j].Position })
	return out
}

func (m *Memory) GetAccount(email string) (domain.GoogleAccount, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	a, ok := m.accounts[email]
	return a, ok
}

func (m *Memory) GetAccountForUser(userID, email string) (domain.GoogleAccount, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	a, ok := m.accounts[email]
	if !ok || a.UserID != userID {
		return domain.GoogleAccount{}, false
	}
	return a, true
}

func (m *Memory) PutAccount(a domain.GoogleAccount) domain.GoogleAccount {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.accounts[a.Email] = a
	return a
}

func (m *Memory) DeleteAccount(userID, email string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.accounts[email]
	if !ok || a.UserID != userID {
		return false
	}
	delete(m.accounts, email)
	return true
}

func (m *Memory) ReorderAccounts(userID string, emails []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	seen := make(map[string]bool, len(emails))
	for i, email := range emails {
		a, ok := m.accounts[email]
		if !ok || a.UserID != userID {
			return fmt.Errorf("unknown account")
		}
		a.Position = i
		m.accounts[email] = a
		seen[email] = true
	}
	rest := make([]domain.GoogleAccount, 0)
	for _, a := range m.accounts {
		if a.UserID == userID && !seen[a.Email] {
			rest = append(rest, a)
		}
	}
	sort.Slice(rest, func(i, j int) bool { return rest[i].Position < rest[j].Position })
	for i, a := range rest {
		a.Position = len(emails) + i
		m.accounts[a.Email] = a
	}
	return nil
}

func (m *Memory) PutExchange(c domain.ExchangeCode) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.exchanges[c.Code] = c
}

func (m *Memory) TakeExchange(code string) (domain.ExchangeCode, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.exchanges[code]
	if ok {
		delete(m.exchanges, code)
	}
	return c, ok
}

func (m *Memory) PurgeExpired(now int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, s := range m.sessions {
		if s.ExpiresAt > 0 && s.ExpiresAt < now {
			delete(m.sessions, k)
		}
	}
	for k, r := range m.auths {
		if r.ExpiresAt > 0 && r.ExpiresAt < now {
			delete(m.auths, k)
		}
	}
	for k, c := range m.exchanges {
		if c.ExpiresAt > 0 && c.ExpiresAt < now {
			delete(m.exchanges, k)
		}
	}
	for k, t := range m.tokens {
		if t.ExpiresAt > 0 && t.ExpiresAt < now {
			delete(m.tokens, k)
		}
	}
}

func (m *Memory) DueReminders(now int64) []domain.Reminder {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.Reminder, 0)
	for _, r := range m.reminders {
		if r.State == "active" && r.FireAt > 0 && r.FireAt <= now {
			out = append(out, r)
		}
	}
	return out
}

func (m *Memory) DueOutbox(now int64) []domain.OutboxItem {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.OutboxItem, 0)
	for _, item := range m.outbox {
		if (item.State == "held" || item.State == "") && item.SendAt > 0 && item.SendAt <= now {
			out = append(out, item)
		}
	}
	return out
}

func (m *Memory) PendingAutoDrafts() []domain.AutoDraft {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.AutoDraft, 0)
	for _, d := range m.drafts {
		if d.State == "pending" {
			out = append(out, d)
		}
	}
	return out
}

func (m *Memory) ListReminders(accountID string) []domain.Reminder {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.Reminder, 0)
	for _, r := range m.reminders {
		if r.AccountID == accountID {
			out = append(out, r)
		}
	}
	return out
}

func (m *Memory) GetReminder(accountID, id string) (domain.Reminder, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.reminders[key(accountID, id)]
	return r, ok
}

func (m *Memory) PutReminder(r domain.Reminder) domain.Reminder {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r.ID == "" {
		r.ID = domain.NewID()
	}
	if r.State == "" {
		r.State = "active"
	}
	m.reminders[key(r.AccountID, r.ID)] = r
	return r
}

func (m *Memory) DeleteReminder(accountID, id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := key(accountID, id)
	if _, ok := m.reminders[k]; !ok {
		return false
	}
	delete(m.reminders, k)
	return true
}

func (m *Memory) ListSnippets(accountID string) []domain.Snippet {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.Snippet, 0)
	for _, s := range m.snippets {
		if s.AccountID == accountID {
			out = append(out, s)
		}
	}
	return out
}

func (m *Memory) GetSnippet(accountID, id string) (domain.Snippet, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.snippets[key(accountID, id)]
	return s, ok
}

func (m *Memory) PutSnippet(s domain.Snippet) domain.Snippet {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s.ID == "" {
		s.ID = domain.NewID()
	}
	m.snippets[key(s.AccountID, s.ID)] = s
	return s
}

func (m *Memory) DeleteSnippet(accountID, id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := key(accountID, id)
	if _, ok := m.snippets[k]; !ok {
		return false
	}
	delete(m.snippets, k)
	return true
}

func (m *Memory) ListAutoDrafts(accountID string) []domain.AutoDraft {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.AutoDraft, 0)
	for _, d := range m.drafts {
		if d.AccountID == accountID {
			out = append(out, d)
		}
	}
	return out
}

func (m *Memory) GetAutoDraft(accountID, threadID string) (domain.AutoDraft, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.drafts[key(accountID, threadID)]
	return d, ok
}

func (m *Memory) PutAutoDraft(d domain.AutoDraft) domain.AutoDraft {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.drafts[key(d.AccountID, d.ThreadID)] = d
	return d
}

func (m *Memory) GetPersonalization(accountID string) (domain.Personalization, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.profiles[accountID]
	return p, ok
}

func (m *Memory) PutPersonalization(p domain.Personalization) domain.Personalization {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.profiles[p.AccountID] = p
	return p
}

func (m *Memory) ListOpens(accountID string, limit int) []domain.Open {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.Open, 0)
	for i := len(m.opens) - 1; i >= 0; i-- {
		if m.opens[i].AccountID != accountID {
			continue
		}
		out = append(out, m.opens[i])
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

func (m *Memory) PutOpen(o domain.Open) domain.Open {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o.ID == "" {
		o.ID = domain.NewID()
	}
	m.opens = append(m.opens, o)
	return o
}

func (m *Memory) GetOpenToken(token string) (domain.OpenToken, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	t, ok := m.tokens[token]
	if !ok {
		return domain.OpenToken{}, false
	}
	if t.ExpiresAt > 0 && t.ExpiresAt < time.Now().Unix() {
		return domain.OpenToken{}, false
	}
	return t, true
}

func (m *Memory) PutOpenToken(t domain.OpenToken) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tokens[t.Token] = t
}

func (m *Memory) ListOutbox(accountID string) []domain.OutboxItem {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]domain.OutboxItem, 0)
	for _, item := range m.outbox {
		if item.AccountID == accountID {
			out = append(out, item)
		}
	}
	return out
}

func (m *Memory) GetOutbox(accountID, id string) (domain.OutboxItem, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	item, ok := m.outbox[key(accountID, id)]
	return item, ok
}

func (m *Memory) PutOutbox(item domain.OutboxItem) domain.OutboxItem {
	m.mu.Lock()
	defer m.mu.Unlock()
	if item.ID == "" {
		item.ID = domain.NewID()
	}
	if item.State == "" {
		item.State = "held"
	}
	m.outbox[key(item.AccountID, item.ID)] = item
	return item
}

func (m *Memory) DeleteOutbox(accountID, id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := key(accountID, id)
	if _, ok := m.outbox[k]; !ok {
		return false
	}
	delete(m.outbox, k)
	return true
}
