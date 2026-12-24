use crate::{
    mail::{FOLDERS, File, Folder, Thread, now, when},
    mime,
    state::{Action, Panel, Screen, State},
};
use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD as B64};
use iridium_types::{Change, Preferences};
use rune::{ColorScheme, FileDialogOptions, Key, KeyEvent, Tx};

#[derive(Clone, Copy, Debug)]
pub enum Command {
    Act(Action),
    Show(Panel),
    Go(Folder),
    Filter(crate::mail::Filter),
    Compose(&'static str),
    Undo,
    AutoDraft,
    Unsubscribe,
    Theme,
    SetTheme(ColorScheme),
    Settings,
    Side,
    Refresh,
    Send(bool),
    Instant,
    Save,
    Attach,
    OpenAttachment,
    Cycle,
    Track,
    SelectAll,
    SelectFrom,
    DeliveryTracking,
    Set(&'static str),
    External(&'static str),
    Shortcut(&'static str, bool, bool),
    Connect,
    Recover,
    Discard,
    DropFile,
    Expand(bool),
    Message(isize),
    Step(isize, bool),
    Toggle,
    Open,
    Back,
    CancelReminder,
}
use Command::*;
use Panel as P;
pub const SECTIONS: [&str; 12] = [
    "Actions",
    "Navigation",
    "Conversations",
    "Labels",
    "Messages",
    "Compose",
    "Pop Out Compose",
    "Format",
    "Folders",
    "Windows",
    "Calendar",
    "Filters",
];
pub fn section(cmd: Command, name: &str, key: &str) -> usize {
    match cmd {
        Show(P::Search | P::Ask | P::Commands) | Undo if key != "⌘ J" => 0,
        Back if name == "Calendar today" => 10,
        Back if name == "Indent or outdent list" => 7,
        Back if !matches!(name, "Back" | "Focus") => 9,
        Step(..) | Message(_) | Open | Back | Show(P::Accounts) => 1,
        Go(_) | Show(P::JumpLabel) => 8,
        Show(P::Snippets) if key == "G ;" => 8,
        Filter(_) => 11,
        Act(Action::ClearLabels | Action::RemoveLabel) | Show(P::Label | P::Move) => 3,
        Compose(_) | Show(P::Resources) | Expand(_) => 4,
        Send(_)
        | Instant
        | Attach
        | Discard
        | Save
        | Cycle
        | Track
        | Show(P::Snippets | P::Schedule) => 5,
        Shortcut(k, primary, shift) => match (k, primary, shift) {
            ("0" | "2" | "-" | "=" | "b", false, _) | ("a", true, true) => 10,
            ("up" | "down" | "left" | "tab" | " ", _, _) => 1,
            ("[" | "]", false, _) => 3,
            ("h" | "n", false, true) | (";", true, _) => 4,
            ("c" | "enter" | "r" | "f", false, true) | ("p", true, true) | ("d", true, _) => 6,
            ("/", true, _) if name == "Save draft and search" => 6,
            ("/" | "f", true, false) => 9,
            ("b" | "i" | "u" | "k" | "o" | "[" | "]", true, false)
            | ("x" | "7" | "8" | "9", true, true) => 7,
            (":" | ";", false, _) if name != "React to comment" => 5,
            (_, true, true) | ("j", true, _) => 5,
            _ => 2,
        },
        Theme | Side | Refresh | Settings | Show(P::Preferences | P::Shortcuts) => 0,
        _ => 2,
    }
}
pub fn commands(s: &State) -> Vec<(Command, String, String)> {
    let mut list = vec![];
    let mut add = |cmd, name: &str, key: &str| list.push((cmd, name.to_owned(), key.to_owned()));
    if s.screen == Screen::Compose || s.panel == P::Shortcuts {
        add(Send(true), "Send and mark Done", "⌘ Enter");
        add(Instant, "Send instantly", "⌘ ⇧ Z");
        add(Save, "Save draft", "⌘ S");
        add(Show(P::Schedule), "Send later", "⌘ ⇧ L");
        if s.editor.source.reminder.is_some() {
            add(CancelReminder, "Remove draft reminder", "");
        }
        add(Show(P::Snippets), "Insert snippet", "⌘ ;");
        add(Show(P::SaveSnippet), "Save snippet", "");
        add(Cycle, "Cycle From", "⌘ ⇧ F");
        add(Attach, "Attach file", "⌘ ⇧ U");
        add(DropFile, "Remove last attachment", "");
        add(Track, "Toggle read status", "⌘ ⇧ R");
        add(Discard, "Discard draft", "⌘ ⇧ ,");
    }
    if s.screen != Screen::Compose || s.panel == P::Shortcuts {
        if s.screen == Screen::Reader || s.panel == P::Shortcuts {
            add(Show(P::Resources), "Open links and attachments", "⌘ O");
        }
        add(Compose("new"), "Compose", "C");
        add(Show(P::LocalDrafts), "Resume a local draft", "");
        add(Show(P::Search), "Search", "/");
        add(Act(Action::Done), "Mark as Done", "E");
        add(Show(P::Remind), "Remind me", "H");
        add(Act(Action::Star), "Star or unstar", "S");
        add(Act(Action::Read), "Mark read or unread", "U");
        add(Act(Action::Restore), "Move to Inbox", "⇧ E");
        add(Undo, "Undo", "Z");
        add(Show(P::Label), "Label", "L");
        add(Show(P::Move), "Move to", "V");
        add(Act(Action::RemoveLabel), "Remove label", "Y");
        add(
            Shortcut("[", false, false),
            "Remove label and move down",
            "[",
        );
        add(Shortcut("]", false, false), "Remove label and move up", "]");
        add(Show(P::JumpLabel), "Go to label", "G L");
        add(Show(P::Snippets), "Go to snippets", "G ;");
        add(Shortcut(" ", false, false), "Page down", "Space");
        add(Shortcut(" ", false, true), "Page up", "⇧ Space");
        add(Shortcut("/", true, false), "Copy private link", "Control /");
        add(Shortcut(";", true, false), "Compose with snippet", "⌘ ;");
        add(Shortcut("d", true, false), "Switch to draft", "⌘ D");
        add(Show(P::Ask), "Ask local AI", "?");
        add(Act(Action::ClearLabels), "Remove all labels", "⇧ Y");
        add(Act(Action::Trash), "Trash", "#");
        add(Act(Action::Spam), "Mark as spam", "!");
        add(Act(Action::Mute), "Mute", "⇧ M");
        add(Unsubscribe, "Unsubscribe", "⌘ U");
        add(Compose("reply"), "Reply", "R");
        add(Compose("all"), "Reply all", "A");
        add(Compose("forward"), "Forward", "F");
        add(AutoDraft, "Auto Draft", "⇧ D");
        add(CancelReminder, "Cancel reminder", "");
        add(Open, "Open or reply all", "Enter");
        add(Back, "Back", "Esc");
        add(Toggle, "Select", "X");
        add(SelectFrom, "Select all from here", "⌘ A");
        add(SelectAll, "Select all", "⌘ ⇧ A");
        add(Step(1, false), "Next conversation", "J");
        add(Step(-1, false), "Previous conversation", "K");
        add(Step(1, true), "Select down", "⇧ J");
        add(Step(-1, true), "Select up", "⇧ K");
        add(Expand(false), "Expand message", "O");
        add(Expand(true), "Expand all", "⇧ O");
        add(Message(1), "Next message", "N");
        add(Message(-1), "Previous message", "P");
        add(Filter(crate::mail::Filter::Unread), "Filter unread", "⇧ U");
        add(
            Filter(crate::mail::Filter::Starred),
            "Filter starred",
            "⇧ S",
        );
        add(
            Filter(crate::mail::Filter::Important),
            "Filter important",
            "⇧ I",
        );
        add(
            Filter(crate::mail::Filter::Awaiting),
            "Filter no reply",
            "⇧ R",
        );
        add(Show(P::SplitSettings), "Split Inbox Settings", "");
        add(Show(P::Split), "Create custom split", "⇧ L");
        add(Show(P::Snippets), "Manage snippets", "T");
        if !s.mail.failed.is_empty() {
            add(Recover, "Review failed delivery", "")
        }
        for &(folder, name, key) in FOLDERS {
            add(
                Go(folder),
                &format!("Go to {name}"),
                &format!("G {}", key.to_uppercase()),
            )
        }
    }
    add(Settings, "Settings", ",");
    add(Show(P::Accounts), "Switch account", "Control 1–9");
    add(Connect, "Add account", "");
    add(Show(P::Preferences), "Personalization", "⌘ ,");
    add(Show(P::Shortcuts), "Keyboard shortcuts", "⌘ ?");
    for &(compose, name, key, primary, shift) in crate::shortcuts::EXTRA {
        if s.panel == P::Shortcuts || compose == (s.screen == Screen::Compose) {
            add(
                Shortcut(key, primary, shift),
                name,
                &format!(
                    "{}{}{}",
                    if primary { "⌘ " } else { "" },
                    if shift { "⇧ " } else { "" },
                    key.to_uppercase()
                ),
            );
        }
    }
    add(Show(P::Commands), "Iridium Command", "⌘ K");
    add(Theme, "Cycle theme", "⌘ ⇧ L");
    if s.panel == P::Commands {
        add(SetTheme(ColorScheme::System), "Use system theme", "");
        add(SetTheme(ColorScheme::Light), "Use light theme", "");
        add(SetTheme(ColorScheme::Dark), "Use dark theme", "");
    }
    add(Side, "Toggle side panel", "⌘ .");
    add(Refresh, "Refresh", "⌘ R");
    if s.panel == P::Commands && s.screen != Screen::Compose {
        for (_, cmd, name, hint) in s.settings() {
            if matches!(
                cmd,
                Set(_)
                    | External(_)
                    | Show(P::Library | P::Rules | P::Delivery | P::DefaultFrom)
                    | DeliveryTracking
            ) {
                add(cmd, name, hint)
            }
        }
    }
    if s.panel == P::Shortcuts {
        for (name, key) in [
            ("Focus", "← → ↑ ↓"),
            ("New browser tab", "⌘ T"),
            ("New browser window", "⌘ N"),
            ("Next or previous tab", "⌘ ⇧ ] / ["),
            ("Select tab", "⌘ 1–9"),
            ("Close tab", "⌘ W"),
            ("Zoom in or out", "⌘ = / −"),
            ("Reset zoom", "⌘ 0"),
            ("Indent or outdent list", "Tab / ⇧ Tab"),
            ("Calendar today", "T"),
        ] {
            add(Back, name, key);
        }
    }
    if s.panel == P::Shortcuts {
        list.retain(|(_, _, k)| !k.is_empty());
        list.sort_by_key(|(c, n, k)| {
            (
                section(*c, n, k),
                match n.as_str() {
                    "Iridium Command" => 0,
                    "Search" => 1,
                    "Undo" => 2,
                    "Ask local AI" => 3,
                    _ => 4,
                },
            )
        });
    }
    let q = s.input.text.to_lowercase();
    if matches!(s.panel, P::Commands | P::Shortcuts) {
        list.retain(|(_, n, k)| n.to_lowercase().contains(&q) || k.to_lowercase().contains(&q))
    }
    list
}

impl State {
    pub fn settings(&self) -> Vec<(&'static str, Command, &'static str, &'static str)> {
        let flag = |on| if on { "On" } else { "Off" };
        let mut items = vec![
            ("My Account", Show(P::Accounts), "Accounts", ""),
            ("My Account", Connect, "Add account", ""),
            (
                "My Account",
                External("https://myaccount.google.com/personal-info"),
                "Edit profile",
                "Google",
            ),
            (
                "My Account",
                External("https://mail.google.com/mail/u/0/#settings/accounts"),
                "Manage aliases",
                "Gmail",
            ),
            (
                "Calendar",
                External("https://calendar.google.com/calendar/u/0/r/settings"),
                "Time zone, meetings and notifications",
                "Google Calendar",
            ),
            (
                "Calendar",
                Show(P::Preferences),
                "Personalization and scheduling",
                "",
            ),
            (
                "Reading",
                Set("images"),
                "Auto-load external images",
                flag(!self.device.block_external_images),
            ),
            (
                "Triage",
                Show(P::Rules),
                "Auto labels, archive and drafts",
                "",
            ),
            ("Triage", Show(P::Library), "Split inbox library", ""),
            ("Triage", Show(P::SplitSettings), "Split inbox", ""),
            (
                "Triage",
                Set("empty"),
                "Hide empty split inboxes",
                flag(self.mail.hide_empty),
            ),
            ("Writing", Show(P::DefaultFrom), "Default sender", ""),
            (
                "Writing",
                Show(P::Delivery),
                "Signature, Auto Bcc and reminders",
                "",
            ),
            ("Writing", Show(P::Snippets), "Snippets", "G ;"),
            (
                "Writing",
                Set("spelling"),
                "Spellcheck",
                flag(self.mail.spellcheck),
            ),
            (
                "Writing",
                Set("complete"),
                "Complete recipients with Tab",
                flag(self.mail.autocomplete),
            ),
            (
                "Writing",
                Set("correct"),
                "Correct common typos",
                flag(self.mail.auto_correct),
            ),
            (
                "Workflow",
                External("https://mail.google.com/mail/u/0/#settings/general"),
                "Vacation reply and notifications",
                "Gmail",
            ),
            ("Workflow", Go(Folder::Opens), "Recent opens", "G P"),
            ("Workflow", Go(Folder::Outbox), "Scheduled mail", "G Q"),
            ("Workflow", Show(P::LocalDrafts), "Local drafts", ""),
            (
                "Workflow",
                DeliveryTracking,
                "Read statuses",
                flag(self.mail.track_default),
            ),
            (
                "Workflow",
                Set("undo"),
                "Undo send",
                match self.mail.undo_seconds.unwrap_or(10) {
                    0 => "Off",
                    30 => "30 seconds",
                    20 => "20 seconds",
                    _ => "10 seconds",
                },
            ),
            (
                "Appearance",
                Theme,
                "Theme",
                match self.device.theme {
                    ColorScheme::System => "System",
                    ColorScheme::Light => "Light",
                    ColorScheme::Dark => "Dark",
                },
            ),
            ("Appearance", Side, "Show side panel", flag(self.side)),
            ("Advanced", Show(P::Shortcuts), "Keyboard shortcuts", "⌘ ?"),
            ("Advanced", Refresh, "Refresh", "⌘ R"),
        ];
        if !self.sample() {
            items.push(("", Show(P::ConfirmLogout), "Sign out", ""));
        }
        items
    }
    pub fn run(&mut self, c: Command, tx: &mut Tx) {
        if matches!(c, Back) && self.panel == P::Split {
            self.back();
            return;
        }
        let old_screen = self.screen;
        self.panel = P::None;
        match c {
            Settings => {
                self.settings_cursor = if self.settings_cursor.is_some() {
                    None
                } else {
                    Some(0)
                }
            }
            Act(a) => self.act(a),
            Show(p) => self.show(p),
            Go(folder) => self.choose(folder),
            Filter(f) => self.toggle_filter(f),
            Compose(k) => self.compose(k),
            Recover => self.compose("failed"),
            Undo => self.undo(),
            Back => self.back(),
            Open => {
                if self.screen == Screen::Reader {
                    self.compose("all")
                } else if self.folder == Folder::Drafts
                    && self.rows().is_empty()
                    && !self.mail.local_drafts.is_empty()
                {
                    self.show(P::LocalDrafts)
                } else {
                    self.open(self.cursor)
                }
            }
            Toggle => self.select(self.cursor, false),
            Step(n, extend) if self.screen != Screen::Compose => self.step(n, extend, tx),
            Step(..) => (),
            Message(n) => {
                if let Some(t) = self.current() {
                    self.message = self
                        .message
                        .saturating_add_signed(n)
                        .min(t.messages.len() - 1);
                    self.expanded.insert(self.message);
                    tx.scroll_into_view(format!("letter-{}", self.message));
                }
            }
            Expand(all) => {
                if let Some(t) = self.current() {
                    let len = t.messages.len();
                    if all {
                        if self.expanded.len() == len {
                            self.expanded.clear()
                        } else {
                            self.expanded = (0..len).collect()
                        }
                    } else if !self.expanded.remove(&self.message) {
                        self.expanded.insert(self.message);
                    }
                }
            }
            Shortcut(k, primary, shift) => {
                if k == "k" && primary {
                    self.show(P::Hyperlink);
                } else if k == ":" && self.screen == Screen::Compose {
                    self.show(P::Emoji);
                } else if k == ";" && self.screen == Screen::Compose {
                    self.show(P::Snippets);
                } else {
                    self.key(
                        &KeyEvent {
                            key: Key::Text(k.into()),
                            mods: rune::Mods {
                                cmd: primary,
                                shift,
                                ..rune::Mods::NONE
                            },
                        },
                        tx,
                    );
                }
            }
            External(url) => {
                let _ = tx.open_url(url);
            }
            Set("images") => {
                self.device.block_external_images = !self.device.block_external_images;
                if self.device.block_external_images {
                    self.remote_images.clear();
                }
                self.save_device();
            }
            Set(name) => {
                let m = &mut self.mail;
                match name {
                    "empty" => m.hide_empty = !m.hide_empty,
                    "spelling" => m.spellcheck = !m.spellcheck,
                    "complete" => m.autocomplete = !m.autocomplete,
                    "correct" => m.auto_correct = !m.auto_correct,
                    "undo" => {
                        m.undo_seconds = Some(match m.undo_seconds.unwrap_or(10) {
                            10 => 20,
                            20 => 30,
                            30 => 0,
                            _ => 10,
                        })
                    }
                    _ => return,
                }
                self.dirty();
            }
            DeliveryTracking => {
                self.mail.track_default = !self.mail.track_default;
                self.dirty();
            }
            SelectAll | SelectFrom => {
                self.clear_selection();
                self.selected = self
                    .rows()
                    .iter()
                    .skip(if matches!(c, SelectFrom) {
                        self.cursor
                    } else {
                        0
                    })
                    .map(|i| self.mail.threads[*i].id.clone())
                    .collect()
            }
            AutoDraft => {
                if let Some(t) = self.current() {
                    self.service(Change::AutoDraft {
                        thread: t.id.clone(),
                        mode: "response".into(),
                    });
                    self.toast("Auto Draft requested");
                }
            }
            CancelReminder if self.screen == Screen::Compose => {
                self.editor.source.reminder = None;
                self.dirty();
                self.toast("Reminder removed");
            }
            CancelReminder => self.reminders(None),
            Unsubscribe => {
                let url = self.current().and_then(|t| {
                    t.last()
                        .unsubscribe
                        .split(',')
                        .map(|s| s.trim().trim_matches(['<', '>']))
                        .find(|s| s.starts_with("https://") || s.starts_with("mailto:"))
                });
                if self.sample() {
                    self.toast("Demo only. No subscription changed.")
                } else if let Some(url) = url {
                    if url.starts_with("https://")
                        && self.current().is_some_and(|t| t.last().one_click)
                    {
                        self.mail.enqueue(crate::mail::Operation::Unsubscribe {
                            url: url.to_owned(),
                        });
                        self.dirty();
                        self.toast("Unsubscribe request queued");
                    } else {
                        let _ = tx.open_url(url);
                    }
                } else {
                    self.toast("This message has no unsubscribe link.")
                }
            }
            Theme | SetTheme(_) => {
                self.device.theme = match c {
                    SetTheme(theme) => theme,
                    _ => match self.device.theme {
                        ColorScheme::System => ColorScheme::Light,
                        ColorScheme::Light => ColorScheme::Dark,
                        ColorScheme::Dark => ColorScheme::System,
                    },
                };
                self.save_device()
            }
            Side => {
                self.side = !self.side;
                self.device.hide_side = !self.side;
                self.save_device()
            }
            Refresh => self.refresh(),
            Connect => self.sign_in(),
            Send(done) => self.deliver(false, done, None),
            Instant => self.deliver_with_delay(false, false, None, 0),
            Save => self.deliver(true, false, None),
            Cycle => self.cycle_from(),
            Track => {
                self.editor.source.track = !self.editor.source.track;
                self.dirty();
                self.toast(if self.editor.source.track {
                    "Read status on"
                } else {
                    "Read status off"
                })
            }
            Attach => self.attach(tx),
            OpenAttachment => {
                let file = self.current().and_then(|thread| {
                    let messages = &thread.messages;
                    messages
                        .get(self.message)
                        .and_then(|m| m.files.first())
                        .or_else(|| messages.iter().rev().find_map(|m| m.files.first()))
                });
                if let Some(file) = file {
                    self.open_attachment(file.clone(), tx);
                } else {
                    self.toast("This conversation has no attachments.");
                }
            }
            DropFile => {
                self.editor.source.files.pop();
                self.dirty();
            }
            Discard => {
                self.forget_edit();
                self.editor = Default::default();
                self.screen = self.previous;
                self.dirty()
            }
        }
        if self.screen == Screen::Compose && old_screen != Screen::Compose {
            tx.scroll_into_view("editor");
            tx.focus_when_shown(
                if self.editor.to.text.is_empty() {
                    "To"
                } else {
                    "body"
                },
                false,
            );
        }
    }

    pub fn choices(&self) -> Vec<(String, String)> {
        match self.panel {
            P::Commands | P::Shortcuts => {
                commands(self).into_iter().map(|(_, n, k)| (n, k)).collect()
            }
            P::Remind | P::Schedule => self
                .time_rows()
                .map(|(name, due)| {
                    let Some(due) = due else {
                        return ("Enter a future date and time.".into(), String::new());
                    };
                    let time = chrono::DateTime::from_timestamp(due, 0)
                        .unwrap()
                        .with_timezone(&chrono::Local);
                    if let Some(name) = name {
                        (name, time.format("%a, %-I:%M %p").to_string())
                    } else {
                        (
                            time.format("%a, %b %-d, %Y").to_string(),
                            format!(
                                "{} {}",
                                time.format("%-I:%M %p"),
                                crate::ui::zone_label(time)
                            ),
                        )
                    }
                })
                .collect(),
            P::JumpLabel | P::Label | P::Move => {
                let mut names: Vec<_> = self
                    .mail
                    .labels
                    .iter()
                    .filter(|(id, name)| id != name)
                    .map(|(_, name)| name)
                    .chain(self.mail.threads.iter().flat_map(Thread::custom))
                    .filter(|s| s.to_lowercase().contains(&self.input.text.to_lowercase()))
                    .cloned()
                    .collect();
                names.sort();
                names.dedup();
                names.into_iter().map(|n| (n, String::new())).collect()
            }
            P::Snippets => self
                .mail
                .features
                .snippets
                .iter()
                .map(|v| (v.name.clone(), v.subject.clone()))
                .collect(),
            P::LocalDrafts => self
                .mail
                .local_drafts
                .iter()
                .map(|d| {
                    let name = if d.subject.is_empty() {
                        "(no subject)".to_owned()
                    } else {
                        d.subject.clone()
                    };
                    (name, d.to.clone())
                })
                .collect(),
            _ => self.more_choices(),
        }
    }
    pub(crate) fn schedule_options(&self) -> impl Iterator<Item = (String, i64)> {
        let first = if self.mail.default_reminder.is_empty() || self.panel == P::Schedule {
            "30m"
        } else {
            &self.mail.default_reminder
        };
        std::iter::once_with(move || {
            when(first)
                .map(|due| (first.to_owned(), due))
                .unwrap_or_else(|| ("30m".into(), now() + 1800))
        })
        .chain(
            ["2h", "tomorrow", "next week"]
                .into_iter()
                .filter_map(|v| when(v).map(|due| (v.to_owned(), due))),
        )
        .chain(
            self.smart_times
                .iter()
                .filter(|_| self.panel == P::Schedule)
                .cloned(),
        )
    }
    // Reserve the first row while typing, even for an incomplete phrase. Enter
    // must never silently fall through to a preset such as "30m".
    fn time_rows(&self) -> impl Iterator<Item = (Option<String>, Option<i64>)> {
        let input = self.input.text.trim();
        let custom = (!input.is_empty()).then(|| (None, when(input)));
        custom.into_iter().chain(
            self.schedule_options()
                .map(|(name, due)| (Some(name), Some(due))),
        )
    }
    pub(crate) fn selected_time(&self) -> Option<i64> {
        self.time_rows()
            .nth(self.menu)?
            .1
            .filter(|due| *due > now())
    }
    pub(crate) fn apply_time(&mut self, due: i64, tx: &mut Tx) {
        match self.panel {
            P::Schedule => {
                if let Some((job, _)) = &self.scheduled {
                    self.change_schedule(job.clone(), Some(due), false)
                } else {
                    self.deliver(false, false, Some(due))
                }
            }
            P::Remind if self.screen == Screen::Compose => {
                self.editor.source.reminder = Some((due, self.if_no_reply));
                self.dirty();
                self.back();
                self.toast("Reminder set for this draft.");
                tx.focus_when_shown("body", false);
            }
            P::Remind => self.reminders(Some(due)),
            _ => (),
        }
    }
    pub fn submit(&mut self, tx: &mut Tx) {
        let p = self.panel;
        let v = self.input.text.trim().to_owned();
        let i = self.menu;
        match p {
            P::Shortcuts => self.back(),
            P::Commands => {
                if let Some((cmd, ..)) = commands(self).get(i) {
                    self.run(*cmd, tx)
                }
            }
            P::Search => self.submit_search(i),
            P::Split if tx.focused() == Some("split-name") => {
                tx.focus_when_shown("split-definition", false)
            }
            P::Split => self.save_split(),
            P::Folders => self.open_folder_entry(i),
            P::Label | P::Move => {
                let value = if v.is_empty() {
                    self.choices()
                        .get(i)
                        .map(|a| a.0.clone())
                        .unwrap_or_default()
                } else {
                    v
                };
                self.label(value, p == P::Move);
            }
            P::Remind | P::Schedule => {
                let Some(due) = self.selected_time() else {
                    self.toast("Try “tomorrow at 3pm” or “in two hours”.");
                    return;
                };
                self.apply_time(due, tx);
            }
            P::Snippets => self.insert(i),
            P::LocalDrafts => {
                if let Some(draft) = self.mail.local_drafts.get(i) {
                    self.edit(draft.clone())
                }
            }
            P::SaveSnippet => self.save_snippet(),
            P::Preferences => {
                let [voice, facts, language, scheduling] =
                    self.fields.each_ref().map(|e| e.text.clone());
                self.service(Change::Preferences(Preferences {
                    voice,
                    facts,
                    language,
                    scheduling,
                }));
                self.panel = P::None;
                self.toast("Preferences saved");
            }
            P::Disconnect => self.end_session(true),
            P::ConfirmLogout => self.end_session(false),
            _ => self.more_submit(tx),
        }
    }
    pub fn key(&mut self, e: &KeyEvent, tx: &mut Tx) -> bool {
        let primary = e.mods.cmd || e.mods.ctrl;
        let shift = e.mods.shift;
        if e.key == Key::Tab && (primary || e.mods.alt) {
            return false;
        }
        if self.screen == Screen::Compose
            && self.panel == Panel::None
            && !primary
            && !shift
            && self.recipient_key(&e.key, tx)
        {
            return true;
        }
        let k = match &e.key {
            Key::Text(v) => v.to_lowercase(),
            Key::Command(c) => c.to_lowercase().to_string(),
            Key::Escape => {
                self.back();
                return true;
            }
            Key::Enter => "enter".into(),
            Key::Up => "up".into(),
            Key::Down => "down".into(),
            Key::Left => "left".into(),
            Key::Right => "right".into(),
            Key::Tab => "tab".into(),
            Key::Delete | Key::Backspace => "delete".into(),
            _ => return false,
        };
        let k = k.as_str();
        // The PDF viewport handles scrolling, zoom and text selection.
        if self.panel == P::Attachment && self.preview.as_ref().is_some_and(File::is_pdf) {
            return false;
        }
        if primary
            && k == "k"
            && !(self.panel == P::None
                && self.screen == Screen::Compose
                && tx.focused() == Some("body")
                && self.editor.body.range().0 != self.editor.body.range().1)
        {
            self.show(P::Commands);
            return true;
        }
        if !matches!(self.panel, P::None | P::Event) {
            if self.panel == P::Folders {
                match k {
                    "left" => self.back(),
                    "right" | "enter" => self.open_folder_entry(self.menu),
                    "up" | "down" => {
                        self.menu = self
                            .menu
                            .saturating_add_signed(if k == "up" { -1 } else { 1 })
                            .min(self.folders.len().saturating_sub(1));
                        tx.scroll_into_view(format!("folder-{}", self.menu));
                    }
                    _ => return false,
                }
                return true;
            }
            if self.panel == P::Search && matches!(k, "up" | "down") {
                let count = self.suggestions().len();
                self.menu = if k == "up" {
                    self.menu.saturating_sub(1)
                } else {
                    (self.menu + 1).min(count)
                };
                if self.menu > 0 {
                    tx.scroll_into_view(format!("suggestion-{}", self.menu));
                }
                return true;
            }
            if (self.panel == P::Remind
                || (self.panel == P::Schedule && self.schedule_has_thread()))
                && k == "tab"
            {
                self.if_no_reply = !self.if_no_reply;
                return true;
            }
            if self.panel == P::Resources && k == "tab" {
                let len = self.choices().len();
                if len > 0 {
                    self.menu = (self.menu + if shift { len - 1 } else { 1 }) % len;
                    self.link_index = Some(self.menu);
                    tx.scroll_into_view(format!("choice-{}", self.menu));
                }
                return true;
            }
            match k {
                "enter" => self.submit(tx),
                "up" | "down" if !self.choices().is_empty() => {
                    self.menu = self
                        .menu
                        .saturating_add_signed(if k == "up" { -1 } else { 1 })
                        .min(self.choices().len() - 1);
                    tx.scroll_into_view(format!("choice-{}", self.menu));
                }
                _ => return false,
            }
            return true;
        }
        if let Some(i) = self.settings_cursor
            && !primary
        {
            match k {
                "up" | "down" => {
                    let next = i
                        .saturating_add_signed(if k == "up" { -1 } else { 1 })
                        .min(self.settings().len() - 1);
                    self.settings_cursor = Some(next);
                    tx.scroll_into_view(format!("setting-{next}"));
                    return true;
                }
                "enter" => {
                    if let Some((_, cmd, ..)) = self.settings().get(i) {
                        self.run(*cmd, tx);
                    }
                    return true;
                }
                "," => {
                    self.settings_cursor = None;
                    return true;
                }
                _ => (),
            }
        }
        if e.mods.ctrl
            && let Ok(i) = k.parse::<usize>()
            && i > 0
            && let Some(a) = self.device.identity.accounts.get(i - 1)
        {
            self.switch(a.id.clone());
            return true;
        }
        if self.extra(k, primary, shift, tx) {
            return true;
        }
        if self.screen == Screen::Compose {
            if !primary {
                return false;
            }
            let cmd = match (k, shift) {
                ("enter", _) => Send(true),
                ("z", true) => Instant,
                ("l", true) => Show(P::Schedule),
                ("s", false) => Save,
                (";", false) => Show(P::Snippets),
                ("u", true) => Attach,
                ("f", true) => Cycle,
                ("," | "<", true) => Discard,
                ("r", true) => Track,
                _ => return false,
            };
            self.run(cmd, tx);
            return true;
        }
        if !primary && self.prefix > 0 && self.prefix >= now() {
            self.prefix = 0;
            if let Some((f, ..)) = FOLDERS.iter().find(|f| f.2 == k) {
                self.choose(*f);
                return true;
            }
        }
        if k == "g" && !primary {
            self.prefix = now() + 2;
            return true;
        }
        let cmd = if primary {
            match (k, shift) {
                ("o", false)
                    if self.current().is_some_and(|t| {
                        t.messages
                            .iter()
                            .all(|m| m.links.is_empty() && mime::links(&m.body).next().is_none())
                            && t.messages.iter().map(|m| m.files.len()).sum::<usize>() == 1
                    }) =>
                {
                    OpenAttachment
                }
                ("o", false) => Show(P::Resources),
                ("u", _) => Unsubscribe,
                ("a", true) => SelectAll,
                ("a", false) => SelectFrom,
                ("r", _) => Refresh,
                (".", _) => Side,
                (",", _) => Show(P::Preferences),
                ("l", true) => Theme,
                _ => return false,
            }
        } else {
            match (k, shift) {
                ("enter", _) => Open,
                ("j" | "down", _) => Step(1, shift),
                ("k" | "up", _) => Step(-1, shift),
                ("s", true) => Filter(crate::mail::Filter::Starred),
                ("u", true) => Filter(crate::mail::Filter::Unread),
                ("i", true) => Filter(crate::mail::Filter::Important),
                ("r", true) => Filter(crate::mail::Filter::Awaiting),
                ("x", _) => Toggle,
                ("e", true) => Act(Action::Restore),
                ("e", false) => Act(Action::Done),
                ("s", _) => Act(Action::Star),
                ("u", _) => Act(Action::Read),
                ("#", _) => Act(Action::Trash),
                ("!", _) => Act(Action::Spam),
                ("m", true) => Act(Action::Mute),
                ("y", true) => Act(Action::ClearLabels),
                ("y", _) => Act(Action::RemoveLabel),
                ("[" | "]", _) => {
                    self.act(Action::RemoveLabel);
                    Step(if k == "[" { 1 } else { -1 }, false)
                }
                ("l", true) => Show(P::Split),
                ("l", false) => Show(P::Label),
                ("v", _) => Show(P::Move),
                ("t", _) => Show(P::Snippets),
                ("h", _) => Show(P::Remind),
                ("c", false) => Compose("new"),
                ("a", _) => Compose("all"),
                ("r", _) => Compose("reply"),
                ("f", _) => Compose("forward"),
                ("d", true) => AutoDraft,
                ("z", _) => Undo,
                ("/", _) => Show(P::Search),
                ("?", _) => Show(P::Ask),
                (",", _) => Settings,
                ("o", _) => Expand(shift),
                ("n", _) => Message(1),
                ("p", _) => Message(-1),
                _ => return false,
            }
        };
        self.run(cmd, tx);
        true
    }
    pub fn attach(&mut self, tx: &mut Tx) {
        let editor = self.editor.source.local_id.clone();
        tx.pick_files(FileDialogOptions::new(), move |s: &mut State, res, _| {
            if s.screen != Screen::Compose || s.editor.source.local_id != editor {
                return;
            }
            if let Ok(Some(files)) = res {
                s.attach_files(files);
            } else if res.is_err() {
                s.toast("The file picker failed.")
            }
        });
    }
    pub fn attach_files(&mut self, files: Vec<rune::FileHandle>) {
        if files.is_empty() || self.screen != Screen::Compose {
            return;
        }
        let draft = self.editor.source.local_id.clone();
        let count = files.len();
        self.editor.pending_files += count;
        self.background(
            async move {
                // Preserve the order from the picker or drop, even for slow providers.
                let mut ready = Vec::with_capacity(count);
                for f in files {
                    if let Ok(data) = f.read().await {
                        let mime = f
                            .mime()
                            .filter(|m| !m.is_empty() && *m != "application/octet-stream")
                            .unwrap_or_else(|| file_type(f.name()));
                        ready.push(File {
                            size: data.len() as u64,
                            name: f.name().into(),
                            mime: mime.into(),
                            data: B64.encode(data).into(),
                            ..File::default()
                        });
                    }
                }
                ready
            },
            move |s, ready, _| {
                if s.editor.source.local_id != draft {
                    return;
                }
                s.editor.pending_files = s.editor.pending_files.saturating_sub(count);
                if ready.len() < count {
                    s.toast("Iridium could not read one or more attachments.");
                }
                s.editor.source.files.extend(ready);
                s.dirty();
            },
        );
    }
    pub fn open_attachment(&mut self, mut file: File, tx: &mut Tx) {
        if !file.mime.starts_with("image/") && !file.is_pdf() {
            self.download(file, tx);
            return;
        }
        self.show(P::Attachment);
        if !file.data.is_empty() || file.attachment.is_empty() {
            self.preview_file(file);
            return;
        }
        // The inline PDF thumbnail may already have requested these bytes.
        self.preview = Some(file.clone());
        if self.pdf.fetching(&file) {
            return;
        }
        let mut api = self.api();
        self.background(
            async move {
                let _ = api.download(&mut file).await;
                file
            },
            |s, file, _| s.attachment_loaded(file),
        );
    }
    pub(crate) fn attachment_loaded(&mut self, file: File) {
        if !file.data.is_empty()
            && let Some(part) = self
                .mail
                .threads
                .iter_mut()
                .find(|t| t.id == self.active)
                .and_then(|t| t.messages.iter_mut().find(|m| m.id == file.message))
                .and_then(|m| m.files.iter_mut().find(|f| f.same_part(&file)))
        {
            part.data = file.data.clone();
        }
        if self.panel == P::Attachment
            && self
                .preview
                .as_ref()
                .is_some_and(|p| p.data.is_empty() && p.same_part(&file))
        {
            if file.data.is_empty() {
                self.back();
                self.toast("Iridium could not load the attachment.");
            } else {
                self.preview_file(file);
            }
        }
    }
    pub fn download(&mut self, mut file: File, tx: &mut Tx) {
        let mut api = self.api();
        let mut options = FileDialogOptions::new();
        options.file_name = Some(file.name.clone());
        tx.pick_save_file(options, move |s: &mut State, res, _| {
            if let Ok(Some(f)) = res {
                s.background(
                    async move {
                        api.download(&mut file).await.ok()?;
                        f.write(&B64.decode(file.data.as_bytes()).ok()?).await.ok()
                    },
                    |s, r, _| {
                        s.toast(if r.is_some() {
                            "Attachment saved"
                        } else {
                            "Iridium could not save the attachment."
                        })
                    },
                )
            }
        });
    }
    pub fn paste(&mut self, content: &rune::ClipboardContent) -> bool {
        if let Some(image) = content.image() {
            self.editor.source.files.push(File {
                name: "clipboard.png".into(),
                mime: "image/png".into(),
                data: B64.encode(image.png()).into(),
                ..File::default()
            });
        } else if let Some(f) = mime::data_image(content.text()) {
            self.editor.source.files.push(f)
        } else {
            #[cfg(not(target_arch = "wasm32"))]
            if let Some(f) = local_image(content) {
                self.editor.source.files.push(f);
                self.dirty();
                return true;
            }
            return false;
        }
        self.dirty();
        true
    }
}

#[cfg(not(target_arch = "wasm32"))]
fn local_image(content: &rune::ClipboardContent) -> Option<File> {
    let path = content
        .files()
        .first()
        .map(|p| p.as_path())
        .unwrap_or_else(|| std::path::Path::new(content.text().trim()));
    let name = path.file_name()?.to_str()?;
    let mime = file_type(name);
    if !path.is_absolute()
        || !mime.starts_with("image/")
        || !path.is_file()
        || path.metadata().ok()?.len() > 20 * 1024 * 1024
    {
        return None;
    }
    Some(File {
        name: name.into(),
        mime: mime.into(),
        data: B64.encode(std::fs::read(path).ok()?).into(),
        ..File::default()
    })
}

fn file_type(name: &str) -> &'static str {
    match name
        .rsplit('.')
        .next()
        .unwrap_or_default()
        .to_lowercase()
        .as_str()
    {
        "png" => "image/png",
        "jpg" | "jpeg" => "image/jpeg",
        "gif" => "image/gif",
        "pdf" => "application/pdf",
        "txt" => "text/plain",
        "csv" => "text/csv",
        "svg" => "image/svg+xml",
        "webp" => "image/webp",
        _ => "application/octet-stream",
    }
}
