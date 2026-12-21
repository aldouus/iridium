use crate::{
    mail::{Draft, Folder, now, when},
    mime,
    state::{Panel as P, Screen, State},
};
use chrono::{Datelike, Local, TimeZone, Timelike};
use rune::{Block, Mark, TextEdit, Tx};

#[cfg(all(target_arch = "wasm32", not(test)))]
#[wasm_bindgen::prelude::wasm_bindgen]
extern "C" {
    #[wasm_bindgen(js_namespace=window,js_name=printConversation)]
    fn print_conversation(text: &str);
}

// Compose context, display name, key, primary modifier, shift modifier.
pub const EXTRA: &[(bool, &str, &str, bool, bool)] = &[
    #[cfg(target_arch = "wasm32")]
    (false, "Print conversation", "p", true, false),
    (false, "Summarize", "i", false, false),
    (false, "Find in page", "f", true, false),
    (false, "Share by email", "s", true, false),
    (false, "Private comment", "m", false, false),
    (false, "React to comment", ":", false, false),
    (false, "Delete last comment", "delete", true, false),
    (false, "Open label menu", "left", false, false),
    (false, "Next split or link", "tab", false, false),
    (false, "Previous split or link", "tab", false, true),
    (false, "Jump to top", "up", true, false),
    (false, "Jump to bottom", "down", true, false),
    (false, "Show headers", "h", false, true),
    (false, "Show new messages", "n", false, true),
    (false, "Separate compose", "c", false, true),
    (false, "Separate reply all", "enter", false, true),
    (false, "Separate reply in conversation", "r", false, true),
    (false, "Separate forward", "f", false, true),
    (false, "Day view", "0", false, false),
    (false, "Week view", "2", false, false),
    (false, "Previous day or week", "-", false, false),
    (false, "Next day or week", "=", false, false),
    (false, "Create event", "b", false, false),
    (false, "Create empty event", "b", false, true),
    (false, "Share availability in calendar", "a", true, true),
    (true, "Focus To", "o", true, true),
    (true, "Focus Cc", "c", true, true),
    (true, "Focus Bcc", "b", true, true),
    (true, "Focus subject", "s", true, true),
    (true, "Focus message", "m", true, true),
    (true, "Move Cc to Bcc", "i", true, true),
    (true, "Remind me", "h", true, true),
    (true, "Ask local AI", "j", true, false),
    (true, "Toggle separate draft", "p", true, true),
    (true, "Save draft and search", "/", true, false),
    (true, "Switch focus", "d", true, false),
    (true, "Bold", "b", true, false),
    (true, "Italic", "i", true, false),
    (true, "Underline", "u", true, false),
    (true, "Strikethrough", "x", true, true),
    (true, "Link", "k", true, false),
    (true, "Text color", "o", true, false),
    (true, "Numbered list", "7", true, true),
    (true, "Bullet list", "8", true, true),
    (true, "Quote", "9", true, true),
    (true, "Indent", "]", true, false),
    (true, "Outdent", "[", true, false),
    (true, "Insert emoji", ":", false, false),
    (true, "Inline snippet", ";", false, false),
];

const EMOJI: &[(&str, &str)] = &[
    ("👍", "Like"),
    ("❤️", "Love"),
    ("👏", "Thanks"),
    ("🎉", "Celebrate"),
    ("😊", "Smile"),
    ("😂", "Laugh"),
    ("✅", "Done"),
];
const COLORS: &[(&str, &str)] = &[
    ("Default", ""),
    ("Gray", "#777777"),
    ("Red", "#c43131"),
    ("Blue", "#205bc4"),
    ("Green", "#197047"),
    ("Purple", "#7340be"),
];

impl State {
    pub fn apply_bcc(&self, d: &mut Draft) {
        let extra = self.mail.auto_bcc.trim();
        if extra.is_empty() {
            return;
        }
        let recipients = [&d.to, &d.cc, &d.bcc]
            .into_iter()
            .flat_map(|s| mime::addresses(s))
            .collect::<Vec<_>>();
        if recipients.iter().any(|a| {
            self.mail.exclude_bcc.split([',', ' ', ';']).any(|x| {
                !x.is_empty()
                    && (a.eq_ignore_ascii_case(x)
                        || a.rsplit_once('@').is_some_and(|(_, domain)| {
                            domain.eq_ignore_ascii_case(x.trim_start_matches('@'))
                        }))
            })
        }) {
            return;
        }
        for addr in mime::addresses(extra) {
            if !recipients.contains(&addr) {
                if !d.bcc.is_empty() {
                    d.bcc.push_str(", ")
                }
                d.bcc.push_str(&addr)
            }
        }
    }
    fn format_body(&mut self, k: &str, shift: bool) -> bool {
        let b = &mut self.editor.body;
        match (k, shift) {
            ("b", false) => b.toggle_mark(Mark::Bold),
            ("i", false) => b.toggle_mark(Mark::Italic),
            ("u", false) => b.toggle_mark(Mark::Underline),
            ("x", true) => b.toggle_mark(Mark::Strike),
            ("7" | "&", true) => b.toggle_block(Block::Numbered(0)),
            ("8" | "*", true) => b.toggle_block(Block::Bullet(0)),
            ("9" | "(", true) => b.toggle_block(Block::Quote),
            ("]", false) => {
                if !b.indent_list() {
                    let (a, _) = b.range();
                    let start = b.text[..a].rfind('\n').map_or(0, |x| x + 1);
                    b.set_caret(start);
                    b.insert("    ");
                    b.set_caret(a + 4);
                }
            }
            ("[", false) => {
                if !b.outdent_list() {
                    let (a, _) = b.range();
                    let start = b.text[..a].rfind('\n').map_or(0, |x| x + 1);
                    if b.text[start..].starts_with("    ") {
                        b.set_selection(start, start + 4);
                        b.insert("");
                        b.set_caret(a.saturating_sub(4).max(start));
                    }
                }
            }
            ("o", false) => self.show(P::Color),
            ("k", false) => self.show(P::Hyperlink),
            _ => return false,
        }
        self.dirty();
        true
    }
    fn cycle_split(&mut self, back: bool) {
        let visible = self
            .mail
            .splits
            .iter()
            .map(String::as_str)
            .chain((!self.mail.hide_calendar_split).then_some(crate::splits::CALENDAR_QUERY))
            .filter(|q| self.split_visible(q))
            .collect::<Vec<_>>();
        let size = visible.len() + 2;
        let pos = match self.folder {
            Folder::Important => 0,
            Folder::Other => 1,
            Folder::Search => visible
                .iter()
                .position(|q| *q == self.query)
                .map_or(0, |n| n + 2),
            _ => 0,
        };
        match (pos + if back { size - 1 } else { 1 }) % size {
            0 => self.choose(Folder::Important),
            1 => self.choose(Folder::Other),
            i => self.search(visible[i - 2].into()),
        }
    }
    pub fn extra(&mut self, k: &str, primary: bool, shift: bool, tx: &mut Tx) -> bool {
        if primary && (k == "?" || k == "/" && shift) {
            self.show(P::Shortcuts);
            return true;
        }
        if self.screen == Screen::Compose {
            if !primary {
                if tx.focused() != Some("body") {
                    return false;
                }
                if k == " " && self.mail.auto_correct {
                    let b = &mut self.editor.body;
                    let (a, end) = b.range();
                    if a == end
                        && let Some(word) = b.text[..a].split_whitespace().next_back()
                        && b.text[..a].ends_with(word)
                        && let Some((_, correct)) = [
                            ("teh", "the"),
                            ("adn", "and"),
                            ("recieve", "receive"),
                            ("thier", "their"),
                            ("dont", "don't"),
                            ("im", "I'm"),
                            ("i", "I"),
                        ]
                        .into_iter()
                        .find(|(bad, _)| *bad == word)
                    {
                        b.set_selection(a - word.len(), a);
                        b.insert(&format!("{correct} "));
                        self.dirty();
                        return true;
                    }
                }
                match k {
                    "tab" if self.editor.body.active_block().is_list() => {
                        if shift {
                            self.editor.body.outdent_list();
                        } else {
                            self.editor.body.indent_list();
                        }
                        self.dirty();
                    }
                    ";" | ":" => {
                        let b = &self.editor.body;
                        let (a, _) = b.range();
                        if a > 0 && !b.text[..a].ends_with(char::is_whitespace) {
                            return false;
                        }
                        self.show(if k == ";" { P::Snippets } else { P::Emoji })
                    }
                    _ => return false,
                }
                return true;
            }
            match (k, shift) {
                ("o" | "c" | "b" | "s" | "m", true) => {
                    tx.focus_when_shown(
                        match k {
                            "o" => "To",
                            "c" => "Cc",
                            "b" => "Bcc",
                            "s" => "subject",
                            _ => "body",
                        },
                        false,
                    );
                }
                ("p", true) => self.detached = !self.detached,
                ("d" | "/", false) => {
                    if !self.wait_for_files() {
                        self.back();
                        if k == "/" {
                            self.show(P::Search)
                        }
                    }
                }
                ("i", true) => {
                    let e = &mut self.editor;
                    if !e.cc.text.is_empty() {
                        let bcc = [e.bcc.text.as_str(), e.cc.text.as_str()]
                            .into_iter()
                            .filter(|v| !v.is_empty())
                            .collect::<Vec<_>>()
                            .join(", ");
                        e.bcc = TextEdit::new(bcc);
                        e.cc = TextEdit::new("");
                        self.dirty();
                    }
                    tx.focus_when_shown("Bcc", false);
                }
                ("h", true) => self.show(P::Remind),
                ("j", false) => self.show(P::Ask),
                _ => return self.format_body(k, shift),
            }
            return true;
        }
        if !primary && self.prefix >= now() {
            match k {
                "l" => self.show(P::JumpLabel),
                ";" => self.show(P::Snippets),
                _ => return false,
            }
            self.prefix = 0;
            return true;
        }
        let cal = self.folder == Folder::Calendar;
        if primary {
            match (k, shift) {
                #[cfg(all(target_arch = "wasm32", not(test)))]
                ("p", false) => {
                    if let Some(t) = self.current() {
                        let page = t
                            .messages
                            .iter()
                            .map(|m| {
                                format!(
                                    "{}\nFrom: {}\nTo: {}\n\n{}",
                                    m.subject, m.from, m.to, m.body
                                )
                            })
                            .collect::<Vec<_>>()
                            .join("\n\n────────────\n\n");
                        print_conversation(&page);
                    }
                }
                ("a", true) if cal => self.show(P::Availability),
                ("d", false) => {
                    if let Some(d) = self.mail.local_drafts.first() {
                        self.edit(d.clone());
                        self.detached = true;
                        tx.focus_when_shown("body", false);
                    }
                }
                (";", false) => {
                    self.compose("new");
                    if self.screen == Screen::Compose {
                        self.show(P::Snippets)
                    }
                }
                ("f", false) => self.show(P::Find),
                ("s", false) => {
                    self.compose("forward");
                    tx.focus_when_shown("To", false);
                }
                ("/", false) => {
                    if let Some(t) = self.current() {
                        tx.copy(self.private_link(&t.id));
                        self.toast("Private link copied");
                    }
                }
                ("delete", _) => {
                    if let Some(id) = self.current().map(|t| t.id.clone())
                        && let Some(notes) = self.mail.notes.get_mut(&id)
                    {
                        notes.pop();
                        self.dirty();
                    }
                }
                ("up" | "down", _) => {
                    if self.screen == Screen::Reader {
                        if k == "up" {
                            tx.scroll_to_y("reading-scroll", 0.)
                        } else {
                            tx.scroll_to_bottom_instant("reading-scroll")
                        }
                    } else {
                        self.step(if k == "up" { isize::MIN } else { isize::MAX }, false, tx)
                    }
                }
                _ => return false,
            }
            return true;
        }
        match (k, shift) {
            ("0" | "2", _) => {
                self.day = if k == "0" && !(cal && self.day.is_some()) {
                    Some(0)
                } else {
                    None
                };
                self.week = 0;
                self.choose(Folder::Calendar)
            }
            ("-" | "=" | "n" | "p" | "t", _) if cal => {
                let step = match k {
                    "-" | "p" => -1,
                    "t" => 0,
                    _ => 1,
                };
                let offset = self.day.as_mut().unwrap_or(&mut self.week);
                *offset = if step == 0 { 0 } else { *offset + step };
                self.request_folder();
            }
            ("b", _) => {
                let mut url =
                    url::Url::parse("https://calendar.google.com/calendar/render?action=TEMPLATE")
                        .unwrap();
                if !shift
                    && !cal
                    && let Some(t) = self.current()
                {
                    url.query_pairs_mut().append_pair("text", &t.last().subject);
                }
                if cal {
                    let date = chrono::DateTime::from_timestamp(self.week_start(), 0)
                        .unwrap()
                        .with_timezone(&Local)
                        .format("%Y%m%d")
                        .to_string();
                    url.query_pairs_mut()
                        .append_pair("dates", &format!("{date}T090000/{date}T100000"));
                }
                let _ = tx.open_url(url.as_str());
            }
            ("left", _) => self.show(P::Folders),
            ("right", _) => {
                if self.screen == Screen::List {
                    self.open(self.cursor)
                } else {
                    self.run(crate::commands::Command::Message(1), tx)
                }
            }
            ("tab", _) if self.screen == Screen::Reader => {
                let n = self.resources().len();
                if n > 0 {
                    let i = self.link_index.map_or(if shift { n - 1 } else { 0 }, |i| {
                        (i + if shift { n - 1 } else { 1 }) % n
                    });
                    self.show(P::Resources);
                    self.menu = i;
                    self.link_index = Some(i);
                }
            }
            ("tab", _) => self.cycle_split(shift),
            (" ", _) if self.screen == Screen::Reader => tx.scroll_by_f64(
                "reading-scroll",
                None,
                Some(if shift { -540. } else { 540. }),
            ),
            (" ", _) => self.step(if shift { -10 } else { 10 }, false, tx),
            ("h", true) => {
                if self.screen == Screen::List {
                    self.open(self.cursor)
                }
                if self.screen == Screen::Reader {
                    self.toggle_header(self.message);
                }
            }
            ("n", true) => self.refresh(),
            ("m", false) => self.show(P::Comment),
            (":", _) => self.show(P::Reaction),
            ("i", false) => {
                if let Some(t) = self.current() {
                    self.answer = t
                        .messages
                        .iter()
                        .rev()
                        .take(5)
                        .map(|m| {
                            format!(
                                "{} · {}",
                                m.sender(),
                                m.body
                                    .trim()
                                    .split_inclusive(['.', '?', '!', '\n'])
                                    .next()
                                    .unwrap_or("")
                                    .chars()
                                    .take(280)
                                    .collect::<String>()
                            )
                        })
                        .collect::<Vec<_>>()
                        .join("\n\n");
                    self.show(P::Summary)
                }
            }
            ("r", true) if self.screen == Screen::List => return false,
            ("c" | "r" | "f" | "enter", true) => {
                self.compose(match k {
                    "c" => "new",
                    "r" => "reply",
                    "f" => "forward",
                    _ => "all",
                });
                self.detached = true;
                tx.focus_when_shown(
                    if self.editor.to.text.is_empty() {
                        "To"
                    } else {
                        "body"
                    },
                    false,
                );
            }
            _ => return false,
        }
        true
    }

    fn resources(&self) -> Vec<(String, String)> {
        let mut rows = vec![];
        if let Some(t) = self.current() {
            for m in &t.messages {
                for link in m
                    .links
                    .iter()
                    .map(String::as_str)
                    .chain(mime::links(&m.body))
                {
                    if link.starts_with("https://") || link.starts_with("http://") {
                        rows.push((link.to_owned(), "Open".into()))
                    }
                }
            }
            rows.extend(
                t.messages
                    .iter()
                    .flat_map(|m| &m.files)
                    .map(|f| (f.name.clone(), "Attachment".into())),
            );
        }
        rows
    }
    fn find_matches(&self) -> Vec<(usize, String)> {
        let q = self.input.text.to_lowercase();
        if self.screen == Screen::Reader {
            self.current()
                .into_iter()
                .flat_map(|t| &t.messages)
                .enumerate()
                .filter_map(|(i, m)| {
                    let line = [m.subject.as_str(), &m.from]
                        .into_iter()
                        .chain(m.body.lines())
                        .find(|line| line.to_lowercase().contains(&q))?;
                    Some((i, line.to_owned()))
                })
                .collect()
        } else {
            self.rows()
                .into_iter()
                .enumerate()
                .filter_map(|(i, j)| {
                    let m = self.mail.threads[j].last();
                    format!("{} {} {}", m.from, m.subject, m.body)
                        .to_lowercase()
                        .contains(&q)
                        .then(|| (i, m.subject.clone()))
                })
                .collect()
        }
    }
    pub fn more_choices(&self) -> Vec<(String, String)> {
        match self.panel {
            P::Rules => std::iter::once(("Add sender rule".into(), String::new()))
                .chain(
                    self.mail
                        .rules
                        .iter()
                        .map(|r| (format!("Remove rule for {}", r.sender), r.label.clone())),
                )
                .collect(),
            P::DefaultFrom => self
                .mail
                .aliases
                .iter()
                .map(|a| {
                    (
                        a.clone(),
                        if *a == self.mail.default_from {
                            "Default".into()
                        } else {
                            String::new()
                        },
                    )
                })
                .collect(),
            P::Library => self
                .presets()
                .map(|p| (p.name.into(), p.query.into()))
                .collect(),
            P::Color | P::Emoji | P::Reaction => (if self.panel == P::Color {
                COLORS
            } else {
                EMOJI
            })
            .iter()
            .map(|(a, b)| (a.to_string(), b.to_string()))
            .collect(),
            P::Resources => self.resources(),
            P::Find => self
                .find_matches()
                .into_iter()
                .map(|(_, s)| (s, String::new()))
                .collect(),
            P::Comment => self
                .current()
                .and_then(|t| self.mail.notes.get(&t.id))
                .into_iter()
                .flatten()
                .map(|v| (v.clone(), "Private".into()))
                .collect(),
            P::Availability => (self.week_start()..self.week_end())
                .step_by(3600)
                .filter_map(|start| {
                    let dt = Local.timestamp_opt(start, 0).single()?;
                    if start < now()
                        || dt.weekday().number_from_monday() > 5
                        || !(9..17).contains(&dt.hour())
                        || self
                            .mail
                            .events
                            .iter()
                            .any(|e| e.start < start + 3600 && e.end > start)
                    {
                        return None;
                    }
                    Some((
                        format!(
                            "{} – {}",
                            dt.format("%a, %b %-d %H:%M"),
                            (dt + chrono::Duration::hours(1)).format("%H:%M %:z")
                        ),
                        "Copy".into(),
                    ))
                })
                .collect(),
            _ => vec![],
        }
    }
    pub fn more_submit(&mut self, tx: &mut Tx) {
        let v = self.input.text.trim().to_string();
        let i = self.menu;
        let choice = self.more_choices().get(i).cloned();
        match self.panel {
            P::DefaultFrom => {
                if let Some((a, _)) = choice {
                    self.mail.default_from = a;
                    self.dirty();
                }
            }
            P::Library => {
                if let Some((_, q)) = choice {
                    self.edit_split(&q);
                    return;
                }
            }
            P::Rules => {
                if i == 0 {
                    self.show(P::Rule);
                    return;
                }
                if i <= self.mail.rules.len() {
                    self.mail.rules.remove(i - 1);
                    self.dirty();
                    self.show(P::Rules);
                }
                return;
            }
            P::Rule => {
                let [sender, label, archive, draft] =
                    self.fields.each_ref().map(|f| f.text.trim().to_string());
                let sender = sender.to_lowercase();
                if !sender.contains('@')
                    || mime::addresses(&sender) != [sender.clone()]
                    || ![&archive, &draft]
                        .iter()
                        .all(|s| matches!(s.to_lowercase().as_str(), "yes" | "no" | ""))
                {
                    self.toast("Enter an email address and use yes or no for each action.");
                    return;
                }
                let archive = archive.eq_ignore_ascii_case("yes");
                let draft = draft.eq_ignore_ascii_case("yes");
                if label.is_empty() && !archive && !draft {
                    self.toast("Add a label or enable an action.");
                    return;
                }
                self.mail.rules.push(crate::mail::Rule {
                    sender,
                    label,
                    archive,
                    draft,
                    since: now(),
                });
                self.dirty();
                self.show(P::Rules);
                return;
            }
            P::Delivery => {
                let [sig, bcc, exclude, remind] =
                    self.fields.each_ref().map(|e| e.text.trim().to_owned());
                if !remind.is_empty() && when(&remind).is_none() {
                    self.toast("Enter a duration such as 30m.");
                    return;
                }
                if !bcc.is_empty()
                    && bcc
                        .split(',')
                        .any(|a| !a.contains('@') || mime::addresses(a).is_empty())
                {
                    self.toast("Check the Auto Bcc address.");
                    return;
                }
                self.mail.signature = sig;
                self.mail.auto_bcc = bcc;
                self.mail.exclude_bcc = exclude;
                self.mail.default_reminder = remind;
                self.dirty();
            }
            P::JumpLabel => {
                if let Some((label, _)) = self.choices().get(i) {
                    self.search(format!("label:\"{}\"", label.replace('"', "")));
                }
                return;
            }
            P::Resources => {
                if let Some((link, kind)) = choice {
                    if kind == "Open" {
                        let _ = tx.open_url(&link);
                    } else {
                        let index = self
                            .resources()
                            .iter()
                            .take(i)
                            .filter(|(_, k)| k == "Attachment")
                            .count();
                        if let Some(f) = self
                            .current()
                            .and_then(|t| t.messages.iter().flat_map(|m| &m.files).nth(index))
                            .cloned()
                        {
                            self.panel = P::None;
                            self.open_attachment(f, tx);
                            return;
                        }
                    }
                }
            }
            P::Find => {
                if let Some((num, _)) = self.find_matches().get(i) {
                    if self.screen == Screen::Reader {
                        self.message = *num;
                        self.expanded.insert(*num);
                        tx.scroll_into_view(format!("letter-{num}"));
                    } else {
                        self.cursor = *num;
                        self.step(0, false, tx);
                    }
                }
            }
            P::Comment | P::Reaction => {
                if let Some(id) = self.current().map(|t| t.id.clone()) {
                    let notes = self.mail.notes.entry(id).or_default();
                    if self.panel == P::Comment {
                        if v.is_empty() {
                            return;
                        }
                        notes.push(v)
                    } else if let (Some(note), Some((icon, _))) = (notes.last_mut(), choice) {
                        note.push(' ');
                        note.push_str(&icon)
                    } else {
                        self.toast("Add a comment first.");
                        return;
                    }
                    self.dirty();
                }
            }
            P::Availability => {
                if let Some((s, _)) = choice {
                    tx.copy(s);
                    self.toast("Availability copied");
                }
            }
            P::Emoji => {
                if let Some((s, _)) = choice {
                    self.editor.body.insert(&s);
                    self.dirty();
                }
            }
            P::Color => {
                if let Some((_, color)) = choice {
                    self.editor
                        .body
                        .set_color((!color.is_empty()).then_some(color.as_str()));
                    self.dirty();
                }
            }
            P::Hyperlink => {
                if !url::Url::parse(&v)
                    .is_ok_and(|u| matches!(u.scheme(), "https" | "http" | "mailto"))
                {
                    self.toast("Enter an HTTP, HTTPS or mailto link.");
                    return;
                }
                self.editor.body.set_mark(Mark::Link(v));
                self.dirty();
            }
            P::Ask if !v.is_empty() => {
                let context = if self.screen == Screen::Compose {
                    self.editor.body.text.clone()
                } else {
                    self.current()
                        .into_iter()
                        .flat_map(|t| &t.messages)
                        .map(|m| m.body.as_str())
                        .collect::<Vec<_>>()
                        .join("\n")
                };
                self.request_id += 1;
                let id = self.request_id;
                self.answer = "Waiting for the local model…".into();
                self.show(P::Answer);
                self.background(async move{
 let response=reqwest::Client::new().post("http://127.0.0.1:11434/api/generate").json(&serde_json::json!({"model":"llama3.2","stream":false,"prompt":format!("{v}\n\nMail text:\n{}",context.chars().take(24000).collect::<String>())})).send().await.ok()?.error_for_status().ok()?.json::<serde_json::Value>().await.ok()?;
 response["response"].as_str().map(str::to_owned)
 },move|s,answer,_|if id==s.request_id&&s.panel==P::Answer{s.answer=answer.unwrap_or_else(||"Iridium could not reach llama3.2 in Ollama. Check the model and local origin permissions.".into())});
                return;
            }
            _ => return,
        }
        self.panel = P::None;
        if self.screen == Screen::Compose {
            tx.focus_when_shown("body", false);
        }
    }
}
