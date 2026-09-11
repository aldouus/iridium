package domain

import "time"

const (
	EventMailHistory    = "mail.history"
	EventReminderFired  = "reminder.fired"
	EventAutoDraftReady = "autodraft.ready"
	EventOpenRecorded   = "open.recorded"
	EventOutboxChanged  = "outbox.changed"
)

// Event is what the websocket feed sends. Bodies never go on the wire —
// the client already has mail locally and only needs a wakeup.
type Event struct {
	Type      string `json:"type"`
	AccountID string `json:"account_id"`
	ThreadID  string `json:"thread_id,omitempty"`
	At        int64  `json:"at"`
	Payload   any    `json:"payload,omitempty"`
}

func NewEvent(typ, accountID, threadID string, payload any) Event {
	return Event{
		Type:      typ,
		AccountID: accountID,
		ThreadID:  threadID,
		At:        time.Now().UnixMilli(),
		Payload:   payload,
	}
}
