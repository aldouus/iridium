//! Public account data. Times are Unix seconds. No Google refresh credentials cross this boundary.
use serde::{Deserialize, Serialize};

mod route;
pub use route::MailRoute;

/// The system authentication session receives only an Iridium grant.
pub const APPLE_CALLBACK: &str = "email.iridium.mail:/oauth/google";

// Gmail inserts this local notification into the owner's mailbox only.
pub const REMINDER_FROM: &str = "reminder@iridium.invalid";
pub const REMINDER_HEADER: &str = "X-Iridium-Reminder";

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct Identity {
    pub user: String,
    pub accounts: Vec<Account>,
}

#[cfg_attr(feature = "sqlx", derive(sqlx::FromRow))]
#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct Account {
    pub id: String,
    pub email: String,
    pub name: String,
    pub picture: String,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct Snapshot {
    pub preferences: Preferences,
    pub snippets: Vec<Snippet>,
    pub jobs: Vec<Job>,
    pub opens: Vec<Hit>,
}

#[cfg_attr(feature = "sqlx", derive(sqlx::FromRow))]
#[derive(Clone, Debug, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Preferences {
    pub voice: String,
    pub facts: String,
    pub language: String,
    pub scheduling: String,
}

#[cfg_attr(feature = "sqlx", derive(sqlx::FromRow))]
#[derive(Clone, Debug, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Snippet {
    pub id: String,
    pub name: String,
    pub html: String,
    pub subject: String,
    pub shared: bool,
}

#[cfg_attr(feature = "sqlx", derive(sqlx::FromRow))]
#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct Job {
    pub id: String,
    pub kind: String,
    pub thread: String,
    pub due: i64,
    pub state: String,
    pub mode: String,
    pub cancel_on_reply: bool,
    pub draft: String,
    pub model: String,
    pub created: i64,
    pub updated: i64,
}

#[cfg_attr(feature = "sqlx", derive(sqlx::FromRow))]
#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct Hit {
    pub message: String,
    pub thread: String,
    pub recipient: String,
    pub device: String,
    pub agent: String,
    pub clicked: bool,
    pub at: i64,
}

#[derive(Clone, Debug, Serialize, Deserialize)]
#[serde(tag = "action", rename_all = "snake_case")]
pub enum Change {
    Preferences(Preferences),
    Snippet(Snippet),
    DeleteSnippet {
        id: String,
    },
    Remind {
        id: String,
        thread: String,
        #[serde(default)]
        created: i64,
        due: i64,
        mode: String,
        cancel_on_reply: bool,
    },
    Schedule {
        id: String,
        thread: String,
        due: i64,
        raw: Option<String>,
        #[serde(default)]
        editor: Option<String>,
        #[serde(default)]
        cancel_on_reply: bool,
        #[serde(default)]
        created: i64,
    },
    Reschedule {
        id: String,
        due: i64,
        cancel_on_reply: bool,
    },
    RestoreScheduled {
        id: String,
    },
    ForgetRestored {
        id: String,
    },
    Cancel {
        id: String,
    },
    AutoDraft {
        thread: String,
        mode: String,
    },
    ClaimDraft {
        thread: String,
    },
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Tracking {
    pub message: String,
    pub thread: String,
    pub recipient: String,
    pub target: Option<String>,
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Signal {
    pub account: String,
    pub event: String,
    pub thread: String,
    pub history: Option<String>,
}

#[derive(Serialize, Deserialize)]
pub struct Access {
    pub token: String,
    pub expires: i64,
}
