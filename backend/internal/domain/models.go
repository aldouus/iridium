package domain

type Reminder struct {
	ID            string `json:"id"`
	AccountID     string `json:"account_id"`
	ThreadID      string `json:"thread_id"`
	FireAt        int64  `json:"fire_at"`
	Mode          string `json:"mode"`
	CancelOnReply bool   `json:"cancel_on_reply"`
	State         string `json:"state"`
}

type Snippet struct {
	ID        string `json:"id"`
	AccountID string `json:"account_id"`
	Name      string `json:"name"`
	BodyHTML  string `json:"body_html"`
	Subject   string `json:"subject,omitempty"`
	Shared    bool   `json:"shared"`
}

type AutoDraft struct {
	AccountID    string `json:"account_id"`
	ThreadID     string `json:"thread_id"`
	GmailDraftID string `json:"gmail_draft_id,omitempty"`
	Type         string `json:"type"`
	State        string `json:"state"`
	Model        string `json:"model,omitempty"`
	CreatedAt    int64  `json:"created_at"`
	UpdatedAt    int64  `json:"updated_at"`
}

type Personalization struct {
	AccountID  string `json:"account_id"`
	Voice      string `json:"voice"`
	Facts      string `json:"facts"`
	Language   string `json:"language"`
	Scheduling string `json:"scheduling"`
}

type OutboxItem struct {
	ID        string `json:"id"`
	AccountID string `json:"account_id"`
	ThreadID  string `json:"thread_id"`
	SendAt    int64  `json:"send_at"`
	State     string `json:"state"`
	Raw       string `json:"-"`
}

type Open struct {
	ID         string `json:"id"`
	AccountID  string `json:"account_id"`
	MessageID  string `json:"message_id"`
	ThreadID   string `json:"thread_id,omitempty"`
	Recipient  string `json:"recipient,omitempty"`
	UserAgent  string `json:"user_agent,omitempty"`
	Device     string `json:"device,omitempty"`
	RecordedAt int64  `json:"recorded_at"`
}

type OpenToken struct {
	Token     string
	AccountID string
	MessageID string
	ThreadID  string
	Recipient string
	TargetURL string
	CreatedAt int64
	ExpiresAt int64
}
