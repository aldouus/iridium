use chrono::{Duration, Local, TimeZone};
use iridium_types::{Change, Snapshot};
use serde::{Deserialize, Serialize};
use std::collections::{BTreeSet, HashMap, HashSet, VecDeque};

pub fn now() -> i64 {
    Local::now().timestamp()
}
pub fn uid() -> String {
    uuid::Uuid::new_v4().to_string()
}

pub fn when(input: &str) -> Option<i64> {
    let input = input.trim().to_lowercase();
    let today = Local::now();
    if input == "tomorrow" || input == "next week" {
        let day = today.date_naive() + Duration::days(if input == "tomorrow" { 1 } else { 7 });
        return Local
            .from_local_datetime(&day.and_hms_opt(8, 0, 0)?)
            .earliest()
            .map(|v| v.timestamp());
    }
    let unit = input.chars().last()?;
    let n = input.strip_suffix(unit)?.trim().parse::<i64>().ok()?;
    if !(1..=3650).contains(&n) {
        return None;
    }
    let factor = match unit {
        'm' => 60,
        'h' => 3600,
        'd' => 86400,
        _ => return None,
    };
    Some(today.timestamp() + n * factor)
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct File {
    pub size: u64,
    pub name: String,
    pub mime: String,
    // Drafts, the reader and file actions can share the same encoded payload.
    pub data: std::sync::Arc<str>,
    pub attachment: String,
    pub message: String,
}

impl File {
    pub fn same_part(&self, other: &Self) -> bool {
        if self.attachment.is_empty() {
            std::sync::Arc::ptr_eq(&self.data, &other.data)
        } else {
            self.message == other.message && self.attachment == other.attachment
        }
    }

    pub fn is_pdf(&self) -> bool {
        crate::mime::pdf_type(&self.mime)
            || self
                .name
                .trim_end()
                .rsplit_once('.')
                .is_some_and(|(_, ext)| ext.eq_ignore_ascii_case("pdf"))
    }
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub enum ImageSource {
    Part(usize),
    Remote(String),
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct InlineImage {
    pub line: usize,
    pub source: ImageSource,
    pub alt: String,
    pub width: Option<u32>,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct Letter {
    pub bcc: String,
    pub in_reply_to: String,
    pub id: String,
    pub from: String,
    pub to: String,
    pub cc: String,
    pub reply_to: String,
    pub subject: String,
    pub body: String,
    // None identifies older cached messages whose image positions were discarded.
    #[serde(default)]
    pub inline: Option<Vec<InlineImage>>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub display_body: Option<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub invitations: Vec<Invitation>,
    // Empty layouts can be plain text or an earlier decoder's failed HTML.
    #[serde(default)]
    pub layout: Option<std::sync::Arc<[crate::mime::layout::Block]>>,
    #[serde(default)]
    pub layout_version: u8,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub incomplete: bool,
    #[serde(default)]
    pub links: Vec<String>,
    pub date: i64,
    pub reference: String,
    pub references: String,
    pub unsubscribe: String,
    pub one_click: bool,
    pub files: Vec<File>,
    pub sent: bool,
    pub draft: bool,
}
impl Letter {
    pub fn involves(&self, email: &str) -> bool {
        !email.is_empty()
            && [&self.from, &self.to, &self.cc, &self.bcc]
                .iter()
                .any(|header| {
                    header
                        .split(['<', '>', ','])
                        .any(|address| address.trim().eq_ignore_ascii_case(email))
                })
    }
    pub fn sender(&self) -> &str {
        let name = self
            .from
            .split('<')
            .next()
            .unwrap_or("")
            .trim()
            .trim_matches('"');
        if name.is_empty() {
            self.from.trim_matches(['<', '>'])
        } else {
            name
        }
    }
}
#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct Thread {
    #[serde(default)]
    pub reminded_at: i64,
    pub id: String,
    pub labels: BTreeSet<String>,
    pub messages: Vec<Letter>,
    pub snippet: String,
}
impl Thread {
    pub fn activity(&self) -> i64 {
        self.reminded_at.max(self.last().date)
    }
    pub fn replied_since(&self, created: i64) -> bool {
        self.messages
            .iter()
            .any(|m| !m.sent && !m.draft && m.date > created)
    }
    pub fn last(&self) -> &Letter {
        self.messages.last().expect("A thread needs a message.")
    }
    pub fn has(&self, label: &str) -> bool {
        self.labels.contains(label)
    }
    pub fn important(&self) -> bool {
        self.has("IMPORTANT")
            || ![
                "CATEGORY_PROMOTIONS",
                "CATEGORY_SOCIAL",
                "CATEGORY_UPDATES",
                "CATEGORY_FORUMS",
            ]
            .iter()
            .any(|l| self.has(l))
    }
    pub fn muted(&self) -> bool {
        self.has("MUTED") || self.has("Iridium/Muted")
    }
    pub fn contains_message(&self, id: &str) -> bool {
        let id = id.trim_matches(['<', '>']);
        !id.is_empty()
            && self
                .messages
                .iter()
                .any(|m| m.id == id || m.reference.trim_matches(['<', '>']) == id)
    }
    pub fn matches_search(&self, query: &str) -> bool {
        // Split only at top-level operators. Quoted subjects and labels may contain spaces.
        if query.contains(['"', '(', ')']) || query.contains(" or ") || query.contains(" OR ") {
            return self.matches_expression(query, 0);
        }
        query.split_whitespace().all(|part| self.matches_term(part))
    }
    fn matches_expression(&self, query: &str, depth: u8) -> bool {
        if depth > 32 {
            return false;
        }
        let mut quoted = false;
        let mut level = 0usize;
        let mut start = 0;
        let mut matches = true;
        for (i, ch) in query
            .char_indices()
            .chain(std::iter::once((query.len(), ' ')))
        {
            match ch {
                '"' => quoted = !quoted,
                '(' if !quoted => level += 1,
                ')' if !quoted => level = level.saturating_sub(1),
                _ if ch.is_whitespace() && !quoted && level == 0 => {
                    let part = &query[start..i];
                    start = i + ch.len_utf8();
                    if part.is_empty() || part.eq_ignore_ascii_case("and") {
                        continue;
                    }
                    if part.eq_ignore_ascii_case("or") {
                        if matches {
                            return true;
                        }
                        matches = true;
                    } else if let Some(group) =
                        part.strip_prefix('(').and_then(|p| p.strip_suffix(')'))
                    {
                        matches &= self.matches_expression(group, depth + 1);
                    } else {
                        matches &= self.matches_term(part);
                    }
                }
                _ => {}
            }
        }
        matches && !quoted && level == 0
    }
    fn matches_term(&self, part: &str) -> bool {
        let contains = |value: &str, word: &str| value.to_lowercase().contains(word);
        let (op, value) = part.split_once(':').unwrap_or(("", part));
        let value = value.trim_matches('"');
        match op {
            "is" => match value {
                "unread" => self.has("UNREAD"),
                "read" => !self.has("UNREAD"),
                "starred" => self.has("STARRED"),
                "important" => self.important(),
                "muted" => self.muted(),
                _ => false,
            },
            "category" => self.labels.iter().any(|l| {
                l.strip_prefix("CATEGORY_")
                    .is_some_and(|category| category.eq_ignore_ascii_case(value))
            }),
            "in" | "label" => {
                value == "anywhere" || self.labels.iter().any(|l| l.eq_ignore_ascii_case(value))
            }
            "has" if value == "attachment" => self.messages.iter().any(|m| !m.files.is_empty()),
            "from" => self.messages.iter().any(|m| contains(&m.from, value)),
            "to" => self.messages.iter().any(|m| contains(&m.to, value)),
            "cc" => self.messages.iter().any(|m| contains(&m.cc, value)),
            "subject" => self.messages.iter().any(|m| contains(&m.subject, value)),
            "filename" => self
                .messages
                .iter()
                .any(|m| m.files.iter().any(|f| contains(&f.name, value))),
            "rfc822msgid" => self.contains_message(value),
            _ => {
                let part = part.trim_matches('"');
                contains(&self.snippet, part)
                    || self.messages.iter().any(|m| {
                        [&m.from, &m.to, &m.subject, &m.body]
                            .into_iter()
                            .any(|text| contains(text, part))
                    })
            }
        }
    }
    pub fn custom(&self) -> impl Iterator<Item = &String> {
        self.labels.iter().filter(|l| {
            !matches!(
                l.as_str(),
                "INBOX"
                    | "SENT"
                    | "UNREAD"
                    | "STARRED"
                    | "IMPORTANT"
                    | "DRAFT"
                    | "SPAM"
                    | "TRASH"
                    | "MUTED"
                    | "CHAT"
                    | "Iridium/Muted"
            ) && !l.starts_with("CATEGORY_")
        })
    }
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct Guest {
    pub name: String,
    pub email: String,
    pub organizer: bool,
    pub optional: bool,
    pub me: bool,
    pub response: String,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Event {
    pub id: String,
    pub ical_uid: String,
    pub color: String,
    pub guests: Vec<Guest>,
    pub description: String,
    pub meeting: String,
    pub all_day: bool,
    pub title: String,
    pub start: i64,
    pub end: i64,
    pub place: String,
    pub url: String,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct Invitation {
    pub event: Event,
    pub cancelled: bool,
    pub parts: Vec<usize>,
    pub cover: Option<ImageSource>,
}

impl Event {
    pub fn same_occurrence(&self, other: &Self) -> bool {
        self.start == other.start
            && if self.ical_uid.is_empty() || other.ical_uid.is_empty() {
                !self.title.is_empty() && self.title == other.title && self.end == other.end
            } else {
                self.ical_uid == other.ical_uid
            }
    }

    pub fn invitation(&self) -> Option<&Guest> {
        self.guests
            .iter()
            .find(|g| g.me && !g.organizer && !g.email.is_empty() && !self.id.is_empty())
    }
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct Draft {
    #[serde(default)]
    pub schedule_mode: Option<bool>,
    #[serde(default)]
    pub scheduled_at: i64,
    pub local_id: String,
    pub gmail_message: String,
    pub from: String,
    pub to: String,
    pub cc: String,
    pub bcc: String,
    pub subject: String,
    pub body: String,
    pub thread: String,
    pub reply: String,
    pub references: String,
    pub files: Vec<File>,
    pub track: bool,
    #[serde(default)]
    pub rich: String,
    #[serde(default)]
    pub hold_until: i64,
    #[serde(default)]
    pub reminder: Option<(i64, bool)>,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub enum Folder {
    #[default]
    Important,
    Other,
    Starred,
    Drafts,
    Sent,
    Done,
    AutoArchived,
    Reminders,
    Muted,
    All,
    Spam,
    Trash,
    Calendar,
    Chat,
    Outbox,
    Opens,
    Search,
}

pub const FOLDERS: &[(Folder, &str, &str)] = &[
    (Folder::Important, "Important", "i"),
    (Folder::Other, "Other", "o"),
    (Folder::Starred, "Starred", "s"),
    (Folder::Drafts, "Drafts", "d"),
    (Folder::Sent, "Sent", "t"),
    (Folder::Done, "Done", "e"),
    (Folder::Reminders, "Reminders", "h"),
    (Folder::Outbox, "Send Later", "q"),
    (Folder::Muted, "Muted", "m"),
    (Folder::All, "All Mail", "a"),
    (Folder::Spam, "Spam", "!"),
    (Folder::Trash, "Trash", "#"),
    (Folder::Calendar, "Calendar", "c"),
    (Folder::Chat, "Chat", "k"),
    (Folder::Opens, "Recent Opens", "p"),
];
impl Folder {
    pub fn name(self) -> &'static str {
        if self == Self::AutoArchived {
            return "Auto Archived";
        }
        FOLDERS
            .iter()
            .find(|f| f.0 == self)
            .map_or("Search", |f| f.1)
    }
    pub fn query(self) -> &'static str {
        match self {
            // Fetch both inbox splits on startup so their counts and rows share a snapshot.
            Self::Important => "in:inbox",
            Self::Other => {
                "in:inbox -is:important {category:social category:promotions category:updates category:forums}"
            }
            Self::Starred => "is:starred",
            Self::Drafts => "in:drafts",
            Self::Sent => "in:sent",
            Self::Done => "-in:inbox -in:trash -in:spam",
            Self::Muted => "is:muted OR label:Iridium/Muted",
            Self::Spam => "in:spam",
            Self::Trash => "in:trash",
            _ => "",
        }
    }
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub enum Filter {
    #[default]
    All,
    Unread,
    Starred,
    Important,
    Awaiting,
}
impl Filter {
    pub fn name(self) -> &'static str {
        match self {
            Self::All => "All",
            Self::Unread => "Unread",
            Self::Starred => "Starred",
            Self::Important => "Important",
            Self::Awaiting => "No reply",
        }
    }
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Delta {
    pub id: String,
    pub add: Vec<String>,
    pub remove: Vec<String>,
}
impl Delta {
    pub fn between(before: &BTreeSet<String>, after: &Thread) -> Self {
        Self {
            id: after.id.clone(),
            add: after.labels.difference(before).cloned().collect(),
            remove: before.difference(&after.labels).cloned().collect(),
        }
    }
    pub fn apply(&self, t: &mut Thread) {
        for l in &self.remove {
            t.labels.remove(l);
        }
        t.labels.extend(self.add.iter().cloned());
    }
    pub fn inverse(&self) -> Self {
        Self {
            id: self.id.clone(),
            add: self.remove.clone(),
            remove: self.add.clone(),
        }
    }
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub enum Operation {
    Unsubscribe {
        url: String,
    },
    Labels(Delta),
    Service(Change),
    Deliver {
        draft: Box<Draft>,
        save: bool,
        due: Option<i64>,
        archive: bool,
    },
}
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Pending {
    pub id: String,
    pub op: Operation,
}

#[derive(Default, Serialize, Deserialize)]
pub struct Rule {
    pub sender: String,
    pub label: String,
    pub archive: bool,
    pub draft: bool,
    pub since: i64,
}
#[derive(Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Mailbox {
    pub demo_schedules: HashMap<String, Draft>,
    pub auto_archived: HashSet<String>,
    pub rules: Vec<Rule>,
    pub default_from: String,
    pub hide_empty: bool,
    pub spellcheck: bool,
    pub autocomplete: bool,
    pub auto_correct: bool,
    pub undo_seconds: Option<i64>,
    pub signature: String,
    pub auto_bcc: String,
    pub exclude_bcc: String,
    pub default_reminder: String,
    pub track_default: bool,
    pub notes: HashMap<String, Vec<String>>,
    // The cache stores each conversation independently of the queue and editor.
    #[serde(skip)]
    pub threads: Vec<Thread>,
    #[serde(skip)]
    pub changed: HashSet<String>,
    pub history: String,
    // A history gap requires checking older mail too. Persist the remaining IDs across restarts.
    pub recheck: BTreeSet<String>,
    pub aliases: Vec<String>,
    pub labels: HashMap<String, String>,
    pub features: Snapshot,
    pub events: Vec<Event>,
    pub chats: Vec<(String, String)>,
    pub queue: VecDeque<Pending>,
    pub sending: Option<String>,
    pub local_drafts: Vec<Draft>,
    pub failed: Vec<Draft>,
    pub splits: Vec<String>,
    pub recent_searches: Vec<String>,
    pub inactive_splits: Vec<String>,
    pub split_options: HashMap<String, crate::splits::Options>,
    pub hide_calendar_split: bool,
}
impl Mailbox {
    pub fn history_gap(&mut self) {
        self.recheck = self.threads.iter().map(|t| t.id.clone()).collect();
    }

    pub fn recover_interrupted_delivery(&mut self) -> bool {
        if let Some(id) = self.sending.take()
            && self.queue.front().is_some_and(|p| p.id == id)
            && let Some(p) = self.queue.pop_front()
        {
            self.rollback(p.op);
            return true;
        }
        false
    }

    pub fn merge(&mut self, incoming: Vec<Thread>, gone: &[String]) {
        if incoming.is_empty() && gone.is_empty() {
            return;
        }
        let mut items: HashMap<_, _> = self.threads.drain(..).map(|t| (t.id.clone(), t)).collect();
        for id in gone {
            self.auto_archived.remove(id);
            self.notes.remove(id);
            self.recheck.remove(id);
            items.remove(id);
            self.changed.insert(id.clone());
        }
        for mut t in incoming {
            self.recheck.remove(&t.id);
            if t.messages.is_empty() {
                continue;
            }
            if t.has("INBOX")
                && items
                    .get(&t.id)
                    .is_none_or(|old| old.last().id != t.last().id)
            {
                self.auto_archived.remove(&t.id);
                if t.reminded_at < t.last().date
                    && !t.last().sent
                    && !t.last().draft
                    && !self.rules.is_empty()
                {
                    self.apply_rules(&mut t);
                }
            }
            for job in &self.queue {
                if let Operation::Labels(d) = &job.op
                    && d.id == t.id
                {
                    d.apply(&mut t)
                }
            }
            self.changed.insert(t.id.clone());
            items.insert(t.id.clone(), t);
        }
        self.threads = items.into_values().collect();
        self.sort();
    }
    fn apply_rules(&mut self, t: &mut Thread) {
        let before = t.labels.clone();
        let sender = crate::mime::addresses(&t.last().from);
        let mut draft = false;
        for rule in &self.rules {
            if t.last().date <= rule.since || !sender.contains(&rule.sender) {
                continue;
            }
            if !rule.label.is_empty() {
                t.labels.insert(format!("Iridium/{}", rule.label));
            }
            if rule.archive {
                self.auto_archived.insert(t.id.clone());
                t.labels.remove("INBOX");
            }
            draft |= rule.draft;
        }
        if before != t.labels {
            self.enqueue(Operation::Labels(Delta::between(&before, t)))
        }
        if draft {
            self.enqueue(Operation::Service(Change::AutoDraft {
                thread: t.id.clone(),
                mode: "response".into(),
            }))
        }
    }
    pub fn sort(&mut self) {
        self.threads
            .sort_by(|a, b| b.activity().cmp(&a.activity()).then(a.id.cmp(&b.id)));
    }
    pub fn belongs(&self, t: &Thread, folder: Folder) -> bool {
        use Folder::*;
        if folder == Trash {
            return t.has("TRASH");
        }
        if folder == Spam {
            return t.has("SPAM");
        }
        if t.has("TRASH") || t.has("SPAM") {
            return false;
        }
        let reminders = || {
            self.features
                .jobs
                .iter()
                .filter(|j| j.kind == "reminder" && j.thread == t.id)
        };
        let inbox = || {
            !t.muted()
                && t.has("INBOX")
                && !self.splits.iter().any(|q| {
                    self.split_options.get(q).is_some_and(|o| !o.also_in_inbox)
                        && t.matches_search(&q.to_lowercase())
                })
                && (self.hide_calendar_split || !t.matches_search(crate::splits::CALENDAR_QUERY))
        };
        match folder {
            Important => inbox() && t.important(),
            Other => inbox() && !t.important(),
            Starred => t.has("STARRED"),
            Drafts => t.has("DRAFT"),
            Sent => t.has("SENT"),
            Done => !t.has("INBOX") && !t.has("DRAFT"),
            AutoArchived => !t.has("INBOX") && self.auto_archived.contains(&t.id),
            Muted => t.muted(),
            Reminders => {
                reminders().any(|j| matches!(j.state.as_str(), "pending" | "running" | "failed"))
            }
            All | Search => true,
            _ => false,
        }
    }
    pub fn enqueue(&mut self, op: Operation) {
        if let Operation::Labels(delta) = &op {
            self.changed.insert(delta.id.clone());
        }
        self.queue.push_back(Pending { id: uid(), op })
    }
    pub fn rollback(&mut self, op: Operation) {
        match op {
            Operation::Labels(change) => {
                self.changed.insert(change.id.clone());
                if let Some(t) = self.threads.iter_mut().find(|t| t.id == change.id) {
                    change.inverse().apply(t);
                    for pending in &self.queue {
                        if let Operation::Labels(d) = &pending.op
                            && d.id == change.id
                        {
                            d.apply(t)
                        }
                    }
                }
            }
            Operation::Deliver { draft, .. } => self.failed.push(*draft),
            _ => (),
        }
    }
}
