package store

import "mail/internal/domain"

// Store is the persistence seam. Handlers and workers only see this interface.
type Store interface {
	Identity
	Reminders
	Snippets
	AutoDrafts
	Profiles
	Tracking
	Outbox
	Jobs
}

type Identity interface {
	PutUser(domain.User) domain.User
	GetUser(id string) (domain.User, bool)

	PutSession(domain.Session) domain.Session
	GetSession(token string) (domain.Session, bool)
	DeleteSession(token string) bool

	PutAuthRequest(domain.AuthRequest)
	TakeAuthRequest(state string) (domain.AuthRequest, bool)

	ListAccounts(userID string) []domain.GoogleAccount
	GetAccount(email string) (domain.GoogleAccount, bool)
	GetAccountForUser(userID, email string) (domain.GoogleAccount, bool)
	PutAccount(domain.GoogleAccount) domain.GoogleAccount
	DeleteAccount(userID, email string) bool
	ReorderAccounts(userID string, emails []string) error

	PutExchange(domain.ExchangeCode)
	TakeExchange(code string) (domain.ExchangeCode, bool)
	PurgeExpired(now int64)
}

type Reminders interface {
	ListReminders(accountID string) []domain.Reminder
	GetReminder(accountID, id string) (domain.Reminder, bool)
	PutReminder(domain.Reminder) domain.Reminder
	DeleteReminder(accountID, id string) bool
}

type Snippets interface {
	ListSnippets(accountID string) []domain.Snippet
	GetSnippet(accountID, id string) (domain.Snippet, bool)
	PutSnippet(domain.Snippet) domain.Snippet
	DeleteSnippet(accountID, id string) bool
}

type AutoDrafts interface {
	ListAutoDrafts(accountID string) []domain.AutoDraft
	GetAutoDraft(accountID, threadID string) (domain.AutoDraft, bool)
	PutAutoDraft(domain.AutoDraft) domain.AutoDraft
}

type Profiles interface {
	GetPersonalization(accountID string) (domain.Personalization, bool)
	PutPersonalization(domain.Personalization) domain.Personalization
}

type Tracking interface {
	ListOpens(accountID string, limit int) []domain.Open
	PutOpen(domain.Open) domain.Open
	GetOpenToken(token string) (domain.OpenToken, bool)
	PutOpenToken(domain.OpenToken)
}

type Outbox interface {
	ListOutbox(accountID string) []domain.OutboxItem
	GetOutbox(accountID, id string) (domain.OutboxItem, bool)
	PutOutbox(domain.OutboxItem) domain.OutboxItem
	DeleteOutbox(accountID, id string) bool
}

type Jobs interface {
	DueReminders(now int64) []domain.Reminder
	DueOutbox(now int64) []domain.OutboxItem
	PendingAutoDrafts() []domain.AutoDraft
}
