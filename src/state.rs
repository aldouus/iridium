use crate::{cache::Device, demo, mail::*, mime, session::Connection};
use chrono::{Datelike, Duration, Local, TimeZone};
use iridium_types::{Change, Hit, Job, Snippet};
use rune::{TextEdit, Tx};
use std::collections::HashSet;

#[derive(Clone, Copy, Default, PartialEq, Eq, Debug)]
pub enum Screen {
    #[default]
    List,
    Reader,
    Compose,
}
#[derive(Clone, Copy, Default, PartialEq, Eq, Debug)]
pub enum Panel {
    #[default]
    None,
    Commands,
    Shortcuts,
    Delivery,
    Rules,
    Rule,
    Library,
    SplitSettings,
    DefaultFrom,
    JumpLabel,
    Resources,
    Find,
    Comment,
    Reaction,
    Color,
    Hyperlink,
    Emoji,
    Summary,
    Ask,
    Answer,
    Availability,
    Search,
    Folders,
    Remind,
    Schedule,
    Scheduled,
    Label,
    Move,
    Snippets,
    SaveSnippet,
    LocalDrafts,
    Accounts,
    Disconnect,
    Split,
    Preferences,
    Day,
    Event,
    Attachment,
    ConfirmLogout,
}
#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum Action {
    Done,
    Restore,
    Star,
    Read,
    Trash,
    Spam,
    Mute,
    RemoveLabel,
    ClearLabels,
}
#[derive(Default)]
pub struct Editor {
    pub recipients: crate::recipients::Recipients,
    pub pending_files: usize,
    pub dragging_files: bool,
    pub to: TextEdit,
    pub cc: TextEdit,
    pub bcc: TextEdit,
    pub subject: TextEdit,
    pub body: TextEdit,
    pub source: Draft,
}
impl Editor {
    pub fn from(mut d: Draft) -> Self {
        if d.local_id.is_empty() {
            d.local_id = uid();
        }
        Self {
            pending_files: 0,
            recipients: Default::default(),
            dragging_files: false,
            to: TextEdit::new(std::mem::take(&mut d.to)),
            cc: TextEdit::new(std::mem::take(&mut d.cc)),
            bcc: TextEdit::new(std::mem::take(&mut d.bcc)),
            subject: TextEdit::new(std::mem::take(&mut d.subject)),
            body: if d.rich.is_empty() {
                TextEdit::new(std::mem::take(&mut d.body)).rich()
            } else {
                TextEdit::from_html_with_color(&std::mem::take(&mut d.rich))
            }
            .with_return_inserts_newline(true),
            source: d,
        }
    }
    pub fn draft(&self) -> Draft {
        Draft {
            to: self.to.text.clone(),
            cc: self.cc.text.clone(),
            bcc: self.bcc.text.clone(),
            subject: self.subject.text.clone(),
            body: self.body.text.clone(),
            rich: if self.body.marks().is_empty()
                && self
                    .body
                    .blocks()
                    .iter()
                    .all(|b| *b == rune::Block::Paragraph)
            {
                String::new()
            } else {
                self.body.to_html()
            },
            ..self.source.clone()
        }
    }
}

#[derive(Default)]
pub struct SelectionRange {
    anchor: Option<String>,
    // Only remove these IDs when a second Shift-click changes the range.
    added: Vec<String>,
}

#[derive(Default)]
pub struct State {
    #[cfg(any(target_os = "ios", all(test, not(target_arch = "wasm32"))))]
    pub(crate) ios: crate::ios::Navigation,
    pub scheduled: Option<(Job, Draft)>,
    pub schedule_busy: bool,
    pub smart_times: Vec<(String, i64)>,
    pub images: Option<std::sync::Arc<rune::ImageCache>>,
    pub account_photo: Option<crate::remote_images::AccountPhoto>,
    pub favicons: crate::favicons::Favicons,
    pub attachment_images: crate::ui::AttachmentImages,
    pub(crate) remote_images: crate::remote_images::MessageImages,
    pub preview: Option<File>,
    pub pdf: crate::pdf::PdfPreview,
    pub device: Device,
    pub applied_theme: rune::ColorScheme,
    pub mail: Mailbox,
    pub net: Connection,
    pub navigation: crate::navigation::Navigation,
    pub folder: Folder,
    pub filter: Filter,
    pub screen: Screen,
    pub panel: Panel,
    pub input: TextEdit,
    pub editor: Editor,
    pub fields: [TextEdit; 4],
    pub selected: HashSet<String>,
    pub selection_range: SelectionRange,
    pub cursor: usize,
    pub active: String,
    pub expanded: HashSet<usize>,
    pub revealed_history: HashSet<usize>,
    pub detailed_headers: HashSet<usize>,
    pub agenda: crate::agenda::Agenda,
    pub expanded_invites: HashSet<(usize, usize)>,
    pub message: usize,
    pub query: String,
    pub search_contacts: Vec<(String, String)>,
    pub results: HashSet<String>,
    pub page: String,
    pub menu: usize,
    pub undo: Vec<Vec<Delta>>,
    pub notice: String,
    pub until: i64,
    pub prefix: i64,
    pub side: bool,
    pub sidebar_thread: Option<String>,
    pub settings_cursor: Option<usize>,
    pub folders: Vec<crate::folders::Entry>,
    pub split_inactive: bool,
    pub split_drop: Option<(crate::splits::InboxTab, bool)>,
    pub split_category: usize,
    pub split_search: bool,
    pub split_form: crate::splits::Form,
    pub if_no_reply: bool,
    pub week: i64,
    pub day: Option<i64>,
    pub detached: bool,
    pub link_index: Option<usize>,
    pub answer: String,
    pub request_id: u64,
    pub event: usize,
    pub event_anchor: String,
    pub event_id: String,
    pub pending_rsvp: Option<String>,
    pub calendar_minute: i64,
    pub snippet_id: String,
    pub previous: Screen,
    pub last_label: String,
    pub settings_shared: bool,
}
impl State {
    pub fn demo() -> Self {
        Self {
            if_no_reply: true,
            mail: demo::mailbox(),
            side: true,
            device: Device {
                endpoint: crate::cache::origin(),
                ..Device::default()
            },
            ..Self::default()
        }
    }
    pub fn sample(&self) -> bool {
        self.device.session.is_empty()
    }
    pub fn current_account(&self) -> Option<&iridium_types::Account> {
        self.device
            .identity
            .accounts
            .iter()
            .find(|a| a.id == self.device.account)
    }
    pub fn email(&self) -> &str {
        self.current_account()
            .map(|a| a.email.as_str())
            .unwrap_or(if self.sample() { demo::ME } else { "" })
    }
    pub fn toast(&mut self, msg: impl Into<String>) {
        self.notice = msg.into();
        self.until = now() + 5
    }
    pub fn rows(&self) -> Vec<usize> {
        self.rows_in(0..self.mail.threads.len()).collect()
    }
    pub(crate) fn rows_in(
        &self,
        range: std::ops::Range<usize>,
    ) -> impl DoubleEndedIterator<Item = usize> + '_ {
        let query = self.query.to_lowercase();
        range.filter(move |&index| {
            let t = &self.mail.threads[index];
            if self.folder == Folder::Search {
                if !self.results.contains(&t.id) && !t.matches_search(&query) {
                    return false;
                }
            } else if !self.mail.belongs(t, self.folder) {
                return false;
            }
            match self.filter {
                Filter::All => true,
                Filter::Unread => t.has("UNREAD"),
                Filter::Starred => t.has("STARRED"),
                Filter::Important => t.important(),
                Filter::Awaiting => {
                    !t.has("DRAFT")
                        && (t.last().sent
                            || mime::addresses(&t.last().from).iter().any(|a| {
                                self.mail
                                    .aliases
                                    .iter()
                                    .any(|alias| alias.eq_ignore_ascii_case(a))
                            }))
                }
            }
        })
    }
    pub fn current(&self) -> Option<&Thread> {
        if self.screen != Screen::List {
            return self.mail.threads.iter().find(|t| t.id == self.active);
        }
        let rows = self.rows();
        rows.get(self.cursor)
            .or_else(|| rows.last())
            .map(|&i| &self.mail.threads[i])
    }
    fn targets(&self) -> HashSet<String> {
        if self.selected.is_empty() {
            self.current()
                .map(|t| HashSet::from([t.id.clone()]))
                .unwrap_or_default()
        } else {
            self.selected.clone()
        }
    }
    pub fn cancel_answered_reminders(&mut self) {
        self.restore_answered_sends();
        let answered: Vec<_> = self
            .mail
            .features
            .jobs
            .iter()
            .filter(|j| {
                j.kind == "reminder"
                    && j.state == "pending"
                    && j.cancel_on_reply
                    && self
                        .mail
                        .threads
                        .iter()
                        .any(|t| t.id == j.thread && t.replied_since(j.created))
            })
            .map(|j| j.id.clone())
            .collect();
        for id in answered {
            self.service(Change::Cancel { id });
        }
    }

    pub fn reminders(&mut self, due: Option<i64>) {
        let ids = self.targets();
        if ids.is_empty() {
            return;
        }
        let previous: Vec<_> = self
            .mail
            .features
            .jobs
            .iter()
            .filter(|j| j.kind == "reminder" && ids.contains(&j.thread))
            .map(|j| j.id.clone())
            .collect();
        if due.is_none() && previous.is_empty() {
            self.toast("This conversation has no reminder.");
            return;
        }
        self.modify(false, |t| {
            if due.is_some() {
                t.labels.remove("INBOX");
            } else {
                t.labels.insert("INBOX".into());
            }
        });
        for id in previous {
            self.service(Change::Cancel { id });
        }
        if let Some(due) = due {
            for thread in ids {
                self.sent_reminder(thread, due, self.if_no_reply);
            }
            self.toast("Reminder set");
        } else {
            self.toast("Reminder cancelled");
        }
        self.clear_selection();
        self.panel = Panel::None;
        self.screen = Screen::List;
        self.close_thread();
        self.cursor = self.cursor.min(self.rows().len().saturating_sub(1));
    }
    fn close_thread(&mut self) {
        self.active.clear();
        self.remote_images.clear();
    }
    pub fn thread_for_hit(&self, hit: &Hit) -> Option<&Thread> {
        self.mail
            .threads
            .iter()
            .find(|t| t.id == hit.thread || t.contains_message(&hit.message))
    }
    pub fn open_hit(&mut self, hit: &Hit) {
        if let Some(thread) = self.thread_for_hit(hit) {
            self.open_id(thread.id.clone())
        } else {
            self.search(format!(
                "rfc822msgid:{}",
                hit.message.trim_matches(['<', '>'])
            ))
        }
    }
    pub fn choose(&mut self, folder: Folder) {
        self.sidebar_thread = None;
        self.settings_cursor = None;
        if self.screen == Screen::Compose {
            if self.wait_for_files() {
                return;
            }
            self.save_edit();
            self.dirty();
        }
        self.panel = Panel::None;
        self.navigation.fetch = None;
        self.screen = Screen::List;
        self.close_thread();
        self.folder = folder;
        self.clear_selection();
        self.menu = 0;
        self.cursor = 0;
        self.filter = Filter::All;
        self.page.clear();
        self.results.clear();
        if folder != Folder::Search {
            self.query.clear()
        }
        self.request_folder();
    }
    pub fn search(&mut self, q: String) {
        self.query = q;
        self.choose(Folder::Search)
    }
    pub fn toggle_filter(&mut self, f: Filter) {
        self.sidebar_thread = None;
        if f == Filter::Awaiting && self.folder != Folder::Sent {
            self.choose(Folder::Sent)
        }
        self.filter = if self.filter == f { Filter::All } else { f };
        self.cursor = 0;
        self.clear_selection()
    }
    pub fn open(&mut self, index: usize) {
        let Some(&i) = self.rows().get(index) else {
            return;
        };
        self.open_id(self.mail.threads[i].id.clone());
        self.cursor = index;
    }
    pub fn open_id(&mut self, id: String) {
        self.settings_cursor = None;
        self.link_index = None;
        if self.screen == Screen::Compose {
            if self.wait_for_files() {
                return;
            }
            self.save_edit();
            self.dirty();
        }
        let Some(t) = self.mail.threads.iter().find(|t| t.id == id) else {
            self.toast("The message is not in the cache.");
            return;
        };
        self.navigation.fetch = None;
        self.remote_images.clear();
        self.revealed_history.clear();
        self.expanded_invites.clear();
        self.agenda = Default::default();
        if !self.sample() && t.messages.iter().any(mime::layout::needs_refresh) {
            self.mail.recheck.insert(id.clone());
        }
        if self.folder == Folder::Drafts
            && let Some(m) = t.messages.iter().rev().find(|m| m.draft)
        {
            if let Some(saved) = self
                .mail
                .local_drafts
                .iter()
                .find(|d| d.gmail_message == m.id)
            {
                self.edit(saved.clone());
                return;
            }
            let draft = Draft {
                schedule_mode: None,
                scheduled_at: 0,
                rich: String::new(),
                hold_until: 0,
                reminder: None,
                local_id: String::new(),
                gmail_message: m.id.clone(),
                thread: id.clone(),
                from: if m.from.is_empty() {
                    self.email().into()
                } else {
                    m.from.clone()
                },
                to: m.to.clone(),
                cc: m.cc.clone(),
                bcc: m.bcc.clone(),
                subject: m.subject.clone(),
                body: m.body.clone(),
                reply: m.in_reply_to.clone(),
                references: m.references.clone(),
                files: m.files.clone(),
                track: false,
            };
            if self
                .mail
                .features
                .jobs
                .iter()
                .any(|j| j.thread == id && j.kind == "draft" && j.state == "ready")
            {
                self.service(Change::ClaimDraft { thread: id.clone() });
            }
            self.active = id;
            self.edit(draft);
            return;
        }
        self.message = t.messages.len() - 1;
        self.expanded = HashSet::from([self.message]);
        self.detailed_headers.clear();
        self.active = id;
        let unread = t.has("UNREAD");
        self.clear_selection();
        self.screen = Screen::Reader;
        self.panel = Panel::None;
        if unread {
            self.modify(false, |t| {
                t.labels.remove("UNREAD");
            });
        }
    }
    pub fn toggle_header(&mut self, index: usize) {
        self.message = index;
        if self.expanded.insert(index) || !self.detailed_headers.remove(&index) {
            self.detailed_headers.insert(index);
        }
    }
    // A different mailbox, search or filter starts a fresh scroll and animation context.
    pub(crate) fn mail_list_key(&self) -> String {
        let key = rune::memo::digest(&(
            &self.device.account,
            self.folder.name(),
            self.filter.name(),
            &self.query,
        ));
        format!("mail-list-{:x}", key.0)
    }
    pub fn step(&mut self, amount: isize, extend: bool, tx: &mut Tx) {
        let rows = self.rows();
        if rows.is_empty() {
            return;
        }
        let previous = self.cursor.min(rows.len() - 1);
        self.cursor = self
            .cursor
            .saturating_add_signed(amount)
            .min(rows.len() - 1);
        if self.side && self.screen == Screen::List {
            self.sidebar_thread = Some(self.mail.threads[rows[self.cursor]].id.clone());
        }
        if extend {
            self.extend_selection(&rows, previous, self.cursor);
        }
        if self.screen == Screen::Reader {
            self.open(self.cursor)
        } else {
            tx.scroll_center_unless_visible_in_instant(
                self.mail_list_key(),
                format!("conversation-{}", self.mail.threads[rows[self.cursor]].id),
            )
        }
    }
    pub fn clear_selection(&mut self) {
        self.selected.clear();
        self.selection_range = SelectionRange::default();
    }
    pub fn reconcile_selection(&mut self) {
        if self.selected.is_empty() {
            return;
        }
        // A sync can move a selected conversation out of the current view.
        let visible: HashSet<_> = self
            .rows()
            .into_iter()
            .map(|i| &self.mail.threads[i].id)
            .filter(|id| self.selected.contains(*id))
            .collect();
        self.selected.retain(|id| visible.contains(id));
        if let Some(anchor) = &self.selection_range.anchor
            && !self.selected.contains(anchor)
        {
            self.selection_range = SelectionRange::default();
        }
    }
    pub fn select(&mut self, index: usize, extend: bool) {
        let rows = self.rows();
        let Some(&i) = rows.get(index) else { return };
        self.cursor = index;
        if extend {
            self.extend_selection(&rows, index, index);
            return;
        }
        let id = &self.mail.threads[i].id;
        self.selection_range.added.clear();
        if self.selected.remove(id) {
            self.selection_range.anchor = None;
        } else {
            self.selected.insert(id.clone());
            self.selection_range.anchor = Some(id.clone());
        }
    }
    fn extend_selection(&mut self, rows: &[usize], fallback: usize, end: usize) {
        let threads = &self.mail.threads;
        let range = &mut self.selection_range;
        // Resolve the anchor in the current view. Sync can reorder the inbox.
        let start = range
            .anchor
            .as_ref()
            .and_then(|id| rows.iter().position(|&i| threads[i].id == *id))
            .unwrap_or(fallback);
        for id in range.added.drain(..) {
            self.selected.remove(&id);
        }
        range.anchor = Some(threads[rows[start]].id.clone());
        for &i in &rows[start.min(end)..=start.max(end)] {
            let id = &threads[i].id;
            if self.selected.insert(id.clone()) {
                range.added.push(id.clone());
            }
        }
    }
    pub fn back(&mut self) {
        self.prefix = 0;
        if self.agenda.popover.take().is_some() && self.panel == Panel::Day {
            return;
        }
        if self.panel == Panel::Schedule && self.scheduled.is_some() {
            self.panel = Panel::Scheduled;
            return;
        }
        self.scheduled = None;
        if self.panel == Panel::Split {
            if self.split_form.picking_labels {
                self.split_form.picking_labels = false;
            } else {
                self.panel = self.split_form.origin;
            }
            return;
        }
        if self.panel == Panel::None && self.settings_cursor.take().is_some() {
            return;
        }
        if self.panel != Panel::None {
            self.close_preview();
            self.panel = Panel::None;
            return;
        }
        match self.screen {
            Screen::Compose => {
                if self.wait_for_files() {
                    return;
                }
                self.save_edit();
                self.dirty();
                self.screen = self.previous;
            }
            Screen::Reader => {
                self.navigation.fetch = None;
                self.screen = Screen::List;
                self.close_thread();
                self.cursor = self.cursor.min(self.rows().len().saturating_sub(1));
            }
            Screen::List if !self.selected.is_empty() => self.clear_selection(),
            Screen::List if self.filter != Filter::All => self.filter = Filter::All,
            Screen::List => self.choose(Folder::Important),
        }
    }
    pub fn show(&mut self, p: Panel) {
        if p != Panel::Event {
            self.agenda.popover = None;
        }
        if matches!(p, Panel::Schedule | Panel::Scheduled | Panel::Remind) {
            self.agenda.browse = None;
        }
        self.editor.recipients.field = None;
        if !matches!(p, Panel::Scheduled | Panel::Schedule) {
            self.scheduled = None;
        }
        if p == Panel::Schedule {
            self.prepare_schedule();
        }
        if p == Panel::Remind {
            self.if_no_reply = self.screen != Screen::Compose
                || self.editor.source.reminder.is_none_or(|(_, cancel)| cancel);
        }
        if p == Panel::Search {
            self.search_contacts = self.contacts(false);
        }
        if p == Panel::Split {
            self.edit_split("");
            return;
        }
        if p == Panel::SplitSettings {
            self.split_inactive = false;
        }
        if p == Panel::Library {
            self.split_category = 0;
            self.split_search = false;
        }
        self.close_preview();
        self.menu = 0;
        self.input = TextEdit::new("");
        self.panel = p;
        if p == Panel::Folders {
            self.load_account_photo();
            self.folders = self.folder_entries();
            self.menu = self
                .folders
                .iter()
                .position(|e| e.active(self))
                .unwrap_or(0);
        }
        if p == Panel::Rule {
            self.fields = Default::default();
        }
        if p == Panel::Delivery {
            self.fields = [
                &self.mail.signature,
                &self.mail.auto_bcc,
                &self.mail.exclude_bcc,
                &self.mail.default_reminder,
            ]
            .map(TextEdit::new);
        }
        if p == Panel::Preferences {
            let v = &self.mail.features.preferences;
            self.fields = [&v.voice, &v.facts, &v.language, &v.scheduling].map(TextEdit::new);
        }
        if p == Panel::SaveSnippet {
            self.snippet_id.clear();
            self.settings_shared = false;
            self.fields = [
                TextEdit::new(""),
                TextEdit::new(&self.editor.subject.text),
                TextEdit::new(&self.editor.body.text),
                TextEdit::new(""),
            ];
        }
    }
    pub fn modify(&mut self, remember: bool, mut edit: impl FnMut(&mut Thread)) {
        let ids = self.targets();
        let mut changes = vec![];
        for t in &mut self.mail.threads {
            if ids.contains(&t.id) {
                let before = t.labels.clone();
                edit(t);
                if before != t.labels {
                    changes.push(Delta::between(&before, t))
                }
            }
        }
        if changes.is_empty() {
            return;
        }
        if !self.sample() {
            for d in &changes {
                self.mail.enqueue(Operation::Labels(d.clone()))
            }
        }
        if remember {
            self.undo.push(changes);
            self.clear_selection()
        }
        self.cursor = self.cursor.min(self.rows().len().saturating_sub(1));
        self.dirty();
    }
    pub fn undo(&mut self) {
        if let Some(i) = self.mail.queue.iter().rposition(|p| {
            matches!(&p.op,Operation::Deliver{draft,..} if draft.hold_until>now())
                && self.mail.sending.as_ref() != Some(&p.id)
        }) && let Some(Pending {
            op: Operation::Deliver { mut draft, .. },
            ..
        }) = self.mail.queue.remove(i)
        {
            draft.hold_until = 0;
            self.edit(*draft);
            self.toast("Send canceled");
            return;
        }
        let Some(changes) = self.undo.pop() else {
            self.toast("There is no change to undo.");
            return;
        };
        for d in changes {
            let inverse = d.inverse();
            if let Some(t) = self.mail.threads.iter_mut().find(|t| t.id == d.id) {
                inverse.apply(t)
            }
            if !self.sample() {
                self.mail.enqueue(Operation::Labels(inverse))
            }
        }
        self.dirty();
        self.toast("Undone");
    }
    pub fn act(&mut self, action: Action) {
        use Action::*;
        let Some(current) = self.current() else {
            return;
        };
        let star = current.has("STARRED");
        let unread = current.has("UNREAD");
        let label = self.last_label.clone();
        let ids = if self.selected.is_empty() {
            HashSet::from([current.id.clone()])
        } else {
            self.selected.clone()
        };
        self.modify(true, |t| {
            let (add, remove) = match action {
                Done => {
                    t.labels.remove("UNREAD");
                    ("", "INBOX")
                }
                Restore => {
                    t.labels.remove("TRASH");
                    t.labels.remove("SPAM");
                    ("INBOX", "Iridium/Muted")
                }
                Star if star => ("", "STARRED"),
                Star => ("STARRED", ""),
                Read if unread => ("", "UNREAD"),
                Read => ("UNREAD", ""),
                Trash => ("TRASH", "INBOX"),
                Spam => ("SPAM", "INBOX"),
                Mute => ("Iridium/Muted", "INBOX"),
                RemoveLabel => {
                    let name = if t.labels.contains(&label) {
                        Some(label.clone())
                    } else {
                        t.custom().last().cloned()
                    };
                    if let Some(n) = name {
                        t.labels.remove(&n);
                    }
                    return;
                }
                ClearLabels => {
                    for n in t.custom().cloned().collect::<Vec<_>>() {
                        t.labels.remove(&n);
                    }
                    return;
                }
            };
            if !add.is_empty() {
                t.labels.insert(add.into());
            }
            t.labels.remove(remove);
        });
        if matches!(action, Done | Restore) {
            for id in self
                .mail
                .features
                .jobs
                .iter()
                .filter(|j| j.kind == "reminder" && ids.contains(&j.thread))
                .map(|j| j.id.clone())
                .collect::<Vec<_>>()
            {
                self.service(Change::Cancel { id });
            }
        }
        if matches!(action, Done | Trash | Spam | Mute | Restore) {
            self.screen = Screen::List;
            self.close_thread();
        }
        self.toast(match action {
            Done => "Marked as Done",
            Restore => "Moved to Inbox",
            Spam => "Marked as spam",
            Trash => "Moved to Trash",
            Mute => "Muted",
            Star if star => "Star removed",
            Star => "Starred",
            Read if unread => "Marked as read",
            Read => "Marked as unread",
            _ => "Labels removed",
        });
    }
    pub fn label(&mut self, name: String, moving: bool) {
        let name = name.trim();
        if name.is_empty() {
            return;
        }
        self.last_label = name.into();
        let targets = self.targets();
        let remove = !moving
            && self
                .mail
                .threads
                .iter()
                .filter(|t| targets.contains(&t.id))
                .all(|t| t.has(name));
        self.modify(true, |t| {
            if remove {
                t.labels.remove(name);
            } else {
                t.labels.insert(name.into());
            }
            if moving {
                t.labels.remove("INBOX");
            }
        });
        self.panel = Panel::None;
        self.toast(if remove {
            format!("Removed {name}")
        } else {
            format!("Applied {name}")
        });
        if moving {
            self.screen = Screen::List
        }
    }
    pub fn compose(&mut self, kind: &str) {
        self.compose_for(kind, None);
    }
    pub fn compose_for(&mut self, kind: &str, message: Option<usize>) {
        if self.net.loading || (!self.sample() && self.device.account.is_empty()) {
            self.toast("Select a connected account first.");
            return;
        }
        if self.screen == Screen::Compose {
            return;
        }
        let draft = match kind {
            "new" => Draft {
                from: if self.mail.aliases.contains(&self.mail.default_from) {
                    self.mail.default_from.clone()
                } else {
                    self.email().into()
                },
                ..Draft::default()
            },
            "failed" => {
                if let Some(d) = self.mail.failed.pop() {
                    d
                } else {
                    return;
                }
            }
            _ => {
                let Some(t) = self.current() else { return };
                let source = match message {
                    Some(index) => {
                        let Some(m) = t.messages.get(index) else {
                            return;
                        };
                        m
                    }
                    None => t.last(),
                };
                mime::reply(
                    &t.id,
                    source,
                    &self.mail.aliases,
                    kind == "all",
                    kind == "forward",
                )
            }
        };
        if let Some(index) = message {
            self.message = index;
        }
        let mut draft = draft;
        if kind != "failed" {
            draft.track = self.mail.track_default;
            if !self.mail.signature.is_empty() {
                draft.body = format!("\n\n{}{}", self.mail.signature, draft.body);
            }
        }
        self.edit(draft);
        self.editor.body.set_caret(0);
    }
    pub fn edit(&mut self, draft: Draft) {
        self.scheduled = None;
        self.settings_cursor = None;
        self.detached = false;
        if self.screen != Screen::Compose {
            self.previous = self.screen;
        }
        self.editor = Editor::from(draft);
        self.panel = Panel::None;
        self.screen = Screen::Compose;
        self.dirty();
    }
    pub fn wait_for_files(&mut self) -> bool {
        if self.screen == Screen::Compose && self.editor.pending_files > 0 {
            self.toast("Wait for the attachments to finish loading.");
            return true;
        }
        false
    }
    pub fn forget_edit(&mut self) {
        self.mail
            .local_drafts
            .retain(|d| d.local_id != self.editor.source.local_id);
    }
    pub fn save_edit(&mut self) {
        self.forget_edit();
        let draft = self.editor.draft();
        if !draft.files.is_empty()
            || [
                &draft.to,
                &draft.cc,
                &draft.bcc,
                &draft.subject,
                &draft.body,
            ]
            .iter()
            .any(|v| !v.trim().is_empty())
        {
            self.mail.local_drafts.insert(0, draft);
        }
    }
    pub fn cycle_from(&mut self) {
        let aliases = &self.mail.aliases;
        if !aliases.is_empty() {
            let i = aliases
                .iter()
                .position(|a| a == &self.editor.source.from)
                .unwrap_or(0);
            self.editor.source.from = aliases[(i + 1) % aliases.len()].clone();
            self.dirty();
        }
    }
    pub fn deliver(&mut self, save: bool, archive: bool, due: Option<i64>) {
        self.deliver_with_delay(save, archive, due, self.mail.undo_seconds.unwrap_or(10))
    }
    pub fn deliver_with_delay(&mut self, save: bool, archive: bool, due: Option<i64>, delay: i64) {
        if self.screen != Screen::Compose || self.wait_for_files() {
            return;
        }
        let mut d = self.editor.draft();
        if due.is_some() {
            d.scheduled_at = now();
            d.schedule_mode = Some(self.if_no_reply && !d.thread.is_empty());
        }
        if d.reminder.is_some() && due.is_some() {
            self.toast("Remove the draft reminder before you schedule delivery.");
            return;
        }
        if !save {
            self.apply_bcc(&mut d);
        }
        if !mime::valid(&d, save) {
            self.toast("Check the recipient and message headers.");
            return;
        }
        if self.sample() {
            let label = if save { "DRAFT" } else { "SENT" };
            if let Some(due) = due {
                let id = uid();
                self.mail.demo_schedules.insert(id.clone(), d.clone());
                self.service(Change::Schedule {
                    id,
                    created: d.scheduled_at,
                    editor: None,
                    cancel_on_reply: d.schedule_mode.unwrap_or(false),
                    thread: d.thread.clone(),
                    due,
                    raw: None,
                });
            } else {
                let message = Letter {
                    id: uid(),
                    from: d.from,
                    to: d.to,
                    cc: d.cc,
                    bcc: d.bcc,
                    in_reply_to: d.reply,
                    references: d.references,
                    body: d.body.clone(),
                    subject: d.subject,
                    date: now(),
                    sent: !save,
                    draft: save,
                    files: d.files,
                    ..Letter::default()
                };
                let mut target = d.thread.clone();
                if let Some(t) = self.mail.threads.iter_mut().find(|t| t.id == d.thread) {
                    if !d.gmail_message.is_empty() {
                        t.messages.retain(|m| m.id != d.gmail_message);
                        t.labels.remove("DRAFT");
                    }
                    t.messages.push(message);
                    t.labels.insert(label.into());
                    t.snippet = d.body;
                    if archive || (!save && d.reminder.is_some()) {
                        t.labels.remove("INBOX");
                    }
                } else {
                    target = uid();
                    self.mail.threads.insert(
                        0,
                        Thread {
                            id: target.clone(),
                            reminded_at: 0,
                            messages: vec![message],
                            snippet: d.body,
                            labels: [label.into()].into(),
                        },
                    );
                }
                if !save && let Some((due, cancel)) = d.reminder {
                    self.sent_reminder(target, due, cancel);
                }
            }
            self.toast(if save {
                "Demo draft saved"
            } else {
                "Demo only. Iridium did not send mail."
            });
        } else {
            let hold = !save && due.is_none() && delay > 0;
            if hold {
                d.hold_until = now() + delay;
            }
            self.mail.enqueue(Operation::Deliver {
                draft: Box::new(d),
                save,
                due,
                archive,
            });
            if hold {
                self.toast(if cfg!(target_os = "ios") {
                    "Message queued"
                } else {
                    "Queued · Z to undo"
                });
                self.until = now() + delay;
            } else {
                self.toast("Queued");
            }
        }
        self.forget_edit();
        self.editor = Editor::default();
        self.screen = Screen::List;
        self.panel = Panel::None;
        self.dirty();
    }

    pub fn sent_reminder(&mut self, thread: String, due: i64, cancel_on_reply: bool) {
        self.service(Change::Remind {
            id: uid(),
            created: now(),
            thread,
            due,
            cancel_on_reply,
            mode: if cancel_on_reply {
                "if_no_reply"
            } else {
                "always"
            }
            .into(),
        })
    }
    pub fn service(&mut self, op: Change) {
        if !self.sample() {
            self.mail.enqueue(Operation::Service(op.clone()))
        }
        let features = &mut self.mail.features;
        match op {
            Change::Preferences(p) => features.preferences = p,
            Change::DeleteSnippet { id } => features.snippets.retain(|s| s.id != id),
            Change::Snippet(v) => {
                features.snippets.retain(|s| s.id != v.id);
                features.snippets.push(v);
            }
            Change::Cancel { id } => features.jobs.retain(|j| j.id != id),
            Change::RestoreScheduled { id } => {
                if let Some(j) = features.jobs.iter_mut().find(|j| j.id == id) {
                    j.state = "restored".into();
                }
            }
            Change::ForgetRestored { id } => {
                features.jobs.retain(|j| j.id != id);
                self.mail.demo_schedules.remove(&id);
            }
            Change::Remind {
                id,
                thread,
                created,
                due,
                mode,
                cancel_on_reply,
            } => features.jobs.push(Job {
                created,
                id,
                thread,
                due,
                mode,
                cancel_on_reply,
                kind: "reminder".into(),
                state: "pending".into(),
                ..Job::default()
            }),
            Change::Schedule {
                id,
                thread,
                due,
                created,
                cancel_on_reply,
                ..
            } => features.jobs.push(Job {
                created,
                cancel_on_reply,
                mode: "editable".into(),
                id,
                thread,
                due,
                kind: "send".into(),
                state: "pending".into(),
                ..Job::default()
            }),
            Change::AutoDraft { thread, .. } if self.sample() => {
                if let Some(t) = self.mail.threads.iter().find(|t| t.id == thread) {
                    let mut d = mime::reply(&t.id, t.last(), &self.mail.aliases, false, false);
                    d.body = "Thanks for your message.".into();
                    self.edit(d);
                }
            }
            _ => (),
        }
        self.dirty();
    }
    pub fn save_snippet(&mut self) {
        let name = self.fields[0].text.trim().to_owned();
        let html = mime::escape(self.fields[2].text.trim());
        if name.is_empty() || html.is_empty() {
            self.toast("Enter a name and text.");
            return;
        }
        let id = if self.snippet_id.is_empty() {
            uid()
        } else {
            self.snippet_id.clone()
        };
        self.service(Change::Snippet(Snippet {
            id,
            name,
            html,
            subject: self.fields[1].text.clone(),
            shared: self.settings_shared,
        }));
        self.panel = Panel::None;
        self.toast("Snippet saved");
    }
    pub fn insert(&mut self, index: usize) {
        let Some(sn) = self.mail.features.snippets.get(index).cloned() else {
            return;
        };
        if self.screen != Screen::Compose {
            self.show(Panel::SaveSnippet);
            self.snippet_id = sn.id;
            self.settings_shared = sn.shared;
            self.fields = [
                TextEdit::new(sn.name),
                TextEdit::new(sn.subject),
                TextEdit::new(mime::html_to_text(&sn.html)),
                TextEdit::new(""),
            ];
        } else {
            if self.editor.subject.text.is_empty() {
                self.editor.subject = TextEdit::new(sn.subject)
            }
            self.editor.body.insert(&mime::html_to_text(&sn.html));
            self.panel = Panel::None;
            self.dirty();
        }
    }
    pub fn week_start(&self) -> i64 {
        self.week_boundary(self.week)
    }
    pub fn week_end(&self) -> i64 {
        self.week_boundary(self.week + 1)
    }
    fn week_boundary(&self, week: i64) -> i64 {
        let today = Local::now().date_naive();
        let day = if let Some(offset) = self.day {
            today + Duration::days(offset + week - self.week)
        } else {
            today - Duration::days(today.weekday().num_days_from_sunday() as i64)
                + Duration::weeks(week)
        };
        // Some zones move the clock at midnight.
        (0..24)
            .find_map(|hour| {
                Local
                    .from_local_datetime(&day.and_hms_opt(hour, 0, 0)?)
                    .earliest()
            })
            .map_or_else(now, |t| t.timestamp())
    }
}
