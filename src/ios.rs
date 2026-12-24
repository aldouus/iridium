//! One mail session drives the native tabs and the embedded message surface.
//! Pass only visible presentation data to Swift, never a serialized State or Device.
use crate::{
    commands::Command,
    favicons::IconTone,
    mail::{Folder, Letter, Operation, now},
    splits::InboxTab,
    state::{Action, Panel, Screen, State},
};
use base64::{Engine, engine::general_purpose::STANDARD};
use rune::{ColorScheme, TextEdit, Tx};
use serde::Deserialize;
use serde_json::{Value, json};
use std::collections::HashSet;

mod composer;
#[cfg(target_os = "ios")]
mod host;
mod timing;
#[cfg(target_os = "ios")]
pub use host::{dispatch, mount};

#[derive(Default)]
pub(crate) struct Navigation {
    mailbox: (Folder, String),
    pub(crate) search: Option<String>,
    visible: HashSet<String>,
    revision: u64,
    pub(crate) message_menu: Option<String>,
}

#[derive(Deserialize, Default)]
#[serde(default)]
struct Intent {
    action: String,
    value: String,
    id: String,
    reader: String,
    field: String,
    cursor: usize,
    revision: u64,
}

fn page(s: &State) -> &'static str {
    match s.panel {
        Panel::Accounts => return "accounts",
        Panel::ConfirmLogout => return "signout",
        Panel::Disconnect => return "disconnect",
        Panel::Schedule | Panel::Remind => return "timing",
        Panel::None => (),
        _ => return "panel",
    }
    match s.screen {
        Screen::Reader => "reader",
        Screen::Compose => "compose",
        Screen::List if s.settings_cursor.is_some() => "settings",
        Screen::List if s.ios.search.is_some() => "search",
        Screen::List if s.folder == Folder::Calendar => "calendar",
        Screen::List => "mail",
    }
}

fn correspondent(m: &Letter) -> &str {
    if m.sent || m.draft {
        [&m.to, &m.cc, &m.bcc]
            .into_iter()
            .find(|v| !v.trim().is_empty())
            .map_or("", String::as_str)
    } else {
        &m.from
    }
}

fn icon(s: &State, address: &str) -> Option<Value> {
    let (image, tone) = s.favicon(address)?;
    image.with_mip(0, |width, height, pixels| {
        json!({
            "pixels": STANDARD.encode(pixels), "width": width, "height": height,
            "tone": match tone {
                IconTone::Dark => "dark", IconTone::Light => "light", IconTone::Other => ""
            }
        })
    })
}

fn in_inbox(s: &State) -> bool {
    page(s) == "mail" && s.in_split_inbox()
}

// Keep query definitions in the mail core. Positions remain stable as empty
// splits appear and disappear, and a late tap must still match the split name.
fn split_queries(s: &State) -> impl Iterator<Item = (usize, &str)> {
    std::iter::once(crate::splits::CALENDAR_QUERY)
        .chain(s.mail.splits.iter().map(String::as_str))
        .enumerate()
        .filter(|(i, _)| *i != 0 || !s.mail.hide_calendar_split)
}

fn inbox_tabs(s: &State) -> Vec<Value> {
    if !in_inbox(s) {
        return vec![];
    }
    s.inbox_tabs()
        .filter_map(|(tab, count)| {
            let id = match &tab {
                InboxTab::Query(query) => {
                    split_queries(s).find(|(_, q)| *q == query)?.0.to_string()
                }
                _ => tab.name(s).to_owned(),
            };
            Some(json!({"id": id, "name": tab.name(s), "count": count, "active": tab.selected(s)}))
        })
        .collect()
}

fn mailbox(s: &State) -> Value {
    let mut icons = serde_json::Map::new();
    let rows = s
        .rows()
        .into_iter()
        .map(|i| {
            let t = &s.mail.threads[i];
            let m = t.last();
            let address = correspondent(m);
            let domain = s.ios.visible.contains(&t.id)
                .then(|| s.favicons.site(address)).flatten();
            if let Some(key) = &domain
                && !icons.contains_key(key.as_ref())
                && let Some(image) = icon(s, address)
            {
                icons.insert(key.to_string(), image);
            }
            json!({
                "id": t.id, "sender": crate::mail::display_name(address), "subject": m.subject, "date": t.activity(),
                "draft": m.draft, "sent": m.sent,
                "preview": t.snippet, "domain": domain.as_deref().unwrap_or(""),
                "unread": t.has("UNREAD"), "starred": t.has("STARRED"),
                "files": t.messages.iter().any(|m| !m.files.is_empty()),
                "count": t.messages.len(), "selected": s.selected.contains(&t.id)
            })
        })
        .collect::<Vec<_>>();
    let mut extra = vec![];
    match s.folder {
        Folder::Drafts | Folder::Outbox => {
            for job in &s.mail.features.jobs {
                let restored = job.kind == "send" && job.state == "restored";
                if (s.folder == Folder::Drafts) != restored
                    || !matches!(job.kind.as_str(), "send" | "draft")
                {
                    continue;
                }
                let editable = restored
                    || (job.kind == "send" && job.state == "pending" && job.mode == "editable");
                let title = s
                    .mail
                    .threads
                    .iter()
                    .find(|t| t.id == job.thread)
                    .map(|t| t.last().subject.as_str())
                    .filter(|v| !v.is_empty())
                    .unwrap_or(if restored {
                        "Restored draft"
                    } else if job.kind == "draft" {
                        "Auto Draft"
                    } else {
                        "Scheduled message"
                    });
                extra.push(json!({
                    "id": job.id, "title": title, "detail": if restored { "Scheduled send stopped" } else { &job.state },
                    "date": if restored { job.updated } else { job.due },
                    "action": if editable { "preview" } else if job.state == "running" { "" } else { "cancel" }
                }));
            }
        }
        Folder::Chat => {
            for (i, (name, preview)) in s.mail.chats.iter().enumerate() {
                extra.push(json!({"id": i.to_string(), "title": name, "detail": preview, "date": 0, "action": ""}));
            }
        }
        Folder::Opens => {
            for (i, hit) in s.mail.features.opens.iter().enumerate() {
                extra.push(json!({"id": i.to_string(), "title": hit.recipient, "date": hit.at, "action": "hit",
                "detail": if hit.clicked { "Link clicked" } else { "Message opened" }}));
            }
        }
        _ => {}
    }
    let entries = s.folder_entries().iter().enumerate().map(|(i, entry)| json!({
        "index": i, "name": entry.name, "depth": entry.depth, "divider": entry.divider, "active": entry.active(s),
    })).collect::<Vec<_>>();
    json!({
        "folder": s.folder.name(), "title": if s.folder == Folder::Search { s.split_name(&s.query) } else { s.folder.name() },
        "filter": s.filter.name(), "splits": inbox_tabs(s),
        "more": !s.page.is_empty(), "failed": !s.mail.failed.is_empty(),
        "localDrafts": if s.folder == Folder::Drafts { s.mail.local_drafts.len() } else { 0 },
        "folders": entries, "rows": rows, "icons": icons, "extra": extra
    })
}

// UIKit reports a completed swipe after the transition finishes. A sync,
// keyboard command or a second action can have changed the top page by then.
fn route(s: &State) -> String {
    let id = match s.screen {
        Screen::Reader => &s.active,
        Screen::Compose => &s.editor.source.local_id,
        Screen::List => "",
    };
    format!("{:?}/{:?}/{id}", s.screen, s.panel)
}

// A sync can reorder the inbox while reading. Opening an unread result can
// also remove it from the current filter. Find its neighbors in mailbox order.
fn neighbors(s: &State) -> (Option<usize>, Option<usize>) {
    let Some(at) = s.mail.threads.iter().position(|t| t.id == s.active) else {
        return (None, None);
    };
    // Stop at the nearest match. Scrolling an email must not run a full
    // mailbox search on every frame.
    (
        s.rows_in(0..at).next_back(),
        s.rows_in(at + 1..s.mail.threads.len()).next(),
    )
}

fn snapshot(s: &State) -> Value {
    let screen = page(s);
    let mut data = json!({
        "page": screen, "theme": format!("{:?}", s.device.theme), "email": s.email(),
        "sample": s.sample(), "busy": s.net.loading || s.net.busy,
        "route": route(s),
        "hasReader": s.screen == Screen::Reader ||
            (s.screen == Screen::Compose && s.previous == Screen::Reader),
    });
    if s.screen == Screen::Compose {
        data["editorID"] = json!(s.editor.source.local_id);
        data["reply"] = json!(!s.editor.source.thread.is_empty());
        data["attaching"] = json!(s.editor.pending_files != 0);
    }
    match screen {
        "panel" => {
            if s.panel == Panel::Attachment
                && let Some(pdf) = s.pdf.active()
            {
                let [x, y, width, height] = pdf.bounds();
                data["pdfBounds"] = json!([[x, y], [width, height]]);
            }
            return data;
        }
        "timing" => {
            data["timing"] = timing::snapshot(s);
            data["notice"] = json!(s.notice);
            data["busy"] = json!(s.schedule_busy);
            return data;
        }
        "accounts" | "signout" | "disconnect" => {
            data["accounts"] = Value::Array(
                s.device
                    .identity
                    .accounts
                    .iter()
                    .map(|a| json!({"email": a.email, "name": a.name}))
                    .collect(),
            );
            data["busy"] = json!(s.net.authenticating || s.net.ending);
            data["notice"] = json!(s.notice);
            return data;
        }
        "reader" => {
            if let Some(t) = s.current() {
                let contact = correspondent(t.last());
                let address = crate::mime::addresses(contact)
                    .into_iter()
                    .next()
                    .unwrap_or_default();
                let (previous, next) = neighbors(s);
                data["reader"] = json!({
                    "name": crate::mail::display_name(contact), "address": address,
                    "previous": previous.is_some(), "next": next.is_some(),
                    "menu": s.ios.message_menu.as_ref().filter(|id| t.contains_message(id)),
                    "id": t.id, "starred": t.has("STARRED"), "unread": t.has("UNREAD"),
                    "unsubscribe": !t.last().unsubscribe.is_empty(), "restore": !t.has("INBOX")
                });
            }
            return data;
        }
        "compose" => {
            data["draft"] = composer::draft(s);
            data["notice"] = json!(s.notice);
            return data;
        }
        "calendar" => {
            data["calendar"] =
                json!({"week": s.week_start(), "events": s.mail.events, "pending": s.pending_rsvp});
        }
        "settings" => {
            data["settings"] = Value::Array(s.settings().into_iter().filter(|(_, c, _, _)| !matches!(c, Command::Side))
                .map(|(group, c, title, hint)| json!({
                    "group": group, "title": title, "hint": hint,
                    "kind": match c {
                        Command::Set("undo") => "cycle",
                        Command::Set(_) | Command::DeliveryTracking => "toggle",
                        Command::External(_) => "link", Command::Theme => "theme", _ => "action"
                    }
                })).collect());
        }
        "search" => {
            let query = s.ios.search.as_deref().unwrap_or_default();
            data["query"] = json!(query);
            data["contacts"] = json!(s.search_contacts);
            data["recent"] = json!(s.mail.recent_searches);
            if !query.is_empty() && s.folder == Folder::Search && query == s.query {
                data["mail"] = mailbox(s);
            }
        }
        _ => data["mail"] = mailbox(s),
    }
    data["name"] = json!(s.current_account().map_or("", |account| &account.name));
    data["photo"] = json!(
        s.account_photo
            .as_ref()
            .and_then(|p| p.file.as_ref())
            .map(|f| &f.data)
    );
    data["notice"] = json!(s.notice);
    data["error"] = json!(s.net.error);
    data["undo"] = json!(
        !s.undo.is_empty()
            || s.mail.queue.iter().any(
                |p| matches!(&p.op, Operation::Deliver {draft, ..} if draft.hold_until > now())
            )
    );
    data
}

fn tab(s: &mut State, value: &str) {
    if s.screen != Screen::List || s.panel != Panel::None {
        return;
    }
    if page(s) == "mail" {
        s.ios.mailbox = (s.folder, s.query.clone());
    }
    s.ios.visible.clear();
    s.clear_selection();
    s.settings_cursor = None;
    s.ios.search = None;
    match value {
        "settings" => {
            s.settings_cursor = Some(0);
            s.load_account_photo();
        }
        "calendar" => {
            s.day = None;
            s.choose(Folder::Calendar);
        }
        "search" => {
            s.search_contacts = s.contacts(false);
            s.ios.search = Some(String::new());
        }
        "mail" => {
            let (folder, query) = s.ios.mailbox.clone();
            if folder != s.folder || query != s.query {
                if folder == Folder::Search {
                    s.search(query)
                } else {
                    s.choose(folder)
                }
            }
        }
        _ => {}
    }
}

fn apply(s: &mut State, mut intent: Intent, tx: &mut Tx) {
    use Command::*;
    // Native controls can survive their page during an interactive transition.
    // Never apply an old button or menu action to a different conversation.
    if !intent.reader.is_empty() {
        if page(s) != "reader" || s.active != intent.reader || s.current().is_none() {
            return;
        }
        if intent.action == "act" {
            intent.id.clone_from(&intent.reader);
        }
    }
    if intent.action == "dismiss" {
        if intent.id != route(s) || (s.panel == Panel::None && s.screen == Screen::List) {
            return;
        }
        intent.action = "back".into();
    }
    if matches!(s.panel, Panel::Schedule | Panel::Remind) {
        return timing::apply(s, intent, tx);
    }
    if matches!(
        intent.action.as_str(),
        "edit" | "caret" | "recipient" | "removeFile" | "from" | "track"
    ) {
        return composer::edit(s, intent);
    }
    let Intent {
        action, id, value, ..
    } = intent;
    let value = value.as_str();
    let list = s.screen == Screen::List && s.panel == Panel::None;
    // While the account UI is visible, reject late actions from the mailbox
    // and keep the verifier, session and account IDs in the Rust client.
    if matches!(
        s.panel,
        Panel::Accounts | Panel::Disconnect | Panel::ConfirmLogout
    ) {
        if s.net.authenticating || s.net.ending {
            return;
        }
        match (s.panel, action.as_str()) {
            (_, "back") => s.back(),
            (Panel::Accounts, "connect") => s.sign_in(),
            (Panel::Accounts, "switch" | "first") => {
                if let Some(a) = s.device.identity.accounts.iter().find(|a| a.email == value) {
                    if action == "first" {
                        s.reorder(a.id.clone());
                    } else {
                        s.switch(a.id.clone());
                    }
                }
            }
            (Panel::Accounts, "disconnect") if s.current_account().is_some() => {
                s.show(Panel::Disconnect)
            }
            (Panel::Accounts, "signout") if !s.sample() => s.show(Panel::ConfirmLogout),
            (Panel::Disconnect, "confirm") if !s.sample() && s.email() == value => {
                s.end_session(true)
            }
            (Panel::ConfirmLogout, "confirm") if !s.sample() && s.email() == value => {
                s.end_session(false)
            }
            _ => {}
        }
        return;
    }
    // A swipe can complete after a sync has changed the order. Never fall back
    // to the cursor when the originating conversation has disappeared.
    if !id.is_empty() && matches!(action.as_str(), "open" | "select" | "range" | "act") {
        if list {
            let Some(index) = s.rows().iter().position(|&i| s.mail.threads[i].id == id) else {
                return;
            };
            match action.as_str() {
                "open" => {
                    s.clear_selection();
                    s.open(index);
                    return;
                }
                "select" | "range" => {
                    s.select(index, action == "range");
                    return;
                }
                _ => {
                    s.clear_selection();
                    s.cursor = index;
                }
            }
        } else if s.screen != Screen::Reader || s.active != id || s.panel != Panel::None {
            return;
        }
    }
    let command = match action.as_str() {
        "tab" => return tab(s, value),
        "photo" => return s.load_account_photo(),
        "visible" if list => {
            if value == "yes" {
                s.ios.visible.insert(id);
            } else {
                s.ios.visible.remove(&id);
            }
            return;
        }
        "folder" if list => {
            let Ok(index) = id.parse::<usize>() else {
                return;
            };
            s.folders = s.folder_entries();
            if s.folders
                .get(index)
                .is_some_and(|entry| entry.name == value)
            {
                s.ios.search = None;
                s.ios.visible.clear();
                s.open_folder_entry(index);
            }
            return;
        }
        "inbox" if in_inbox(s) => {
            match id.as_str() {
                "Important" => s.choose(Folder::Important),
                "Other" => s.choose(Folder::Other),
                _ => {
                    let Ok(index) = id.parse::<usize>() else {
                        return;
                    };
                    let query = split_queries(s)
                        .find(|&(i, q)| i == index && s.split_name(q) == value)
                        .map(|(_, q)| q.to_owned());
                    let Some(query) = query else { return };
                    s.search(query);
                }
            }
            return;
        }
        "search" if list && s.ios.search.is_some() => {
            s.ios.search = Some(value.trim().to_owned());
            s.clear_selection();
            s.input = TextEdit::new(value);
            s.submit_search(0);
            return;
        }
        "refresh" => Refresh,
        "more" if list && !s.page.is_empty() => return s.request_folder(),
        "filter" if list => Filter(match value {
            "Unread" => crate::mail::Filter::Unread,
            "Starred" => crate::mail::Filter::Starred,
            "Important" => crate::mail::Filter::Important,
            _ => crate::mail::Filter::All,
        }),
        "clear" => return s.clear_selection(),
        "all" if list => SelectAll,
        "act" if !id.is_empty() || (list && !s.selected.is_empty()) => Act(match value {
            "archive" => Action::Done,
            "restore" => Action::Restore,
            "star" => Action::Star,
            "read" => Action::Read,
            "trash" => Action::Trash,
            "spam" => Action::Spam,
            "mute" => Action::Mute,
            _ => return,
        }),
        "undo" => Undo,
        "compose" if list => {
            s.clear_selection();
            Compose("new")
        }
        "menuShown" if s.ios.message_menu.as_ref() == Some(&id) => {
            s.ios.message_menu = None;
            return;
        }
        "details" | "reply" if page(s) == "reader" => {
            let Some(t) = s.current() else { return };
            let index = if id.is_empty() {
                t.messages.len() - 1
            } else if let Some(i) = t.messages.iter().position(|m| m.id == id) {
                i
            } else {
                return;
            };
            if action == "details" {
                s.toggle_header(index);
                let key = if s.detailed_headers.contains(&index) {
                    format!("header-details-{index}")
                } else {
                    format!("message-{index}")
                };
                tx.scroll_center_unless_visible_in_instant("reading-scroll", key);
            } else {
                let kind = match value {
                    "forward" => "forward",
                    "reply" => "reply",
                    "all" | "dictate" => "all",
                    _ => return,
                };
                s.compose_for(kind, Some(index));
                if value == "dictate" && s.screen == Screen::Compose {
                    s.toast("Tap the microphone on your keyboard to dictate your reply.");
                }
            }
            return;
        }
        "comment" if page(s) == "reader" && !value.trim().is_empty() => {
            s.show(Panel::Comment);
            s.input = TextEdit::new(value);
            s.more_submit(tx);
            tx.scroll_to_bottom_instant("reading-scroll");
            return;
        }
        "step" if page(s) == "reader" => {
            let (previous, next) = neighbors(s);
            if let Some(index) = match value {
                "next" => next,
                "previous" => previous,
                _ => None,
            } {
                let cursor = s.rows_in(0..index).count();
                s.open_id(s.mail.threads[index].id.clone());
                s.cursor = cursor;
                tx.scroll_to_y("reading-scroll", 0.);
            }
            return;
        }
        "back" => return s.back(),
        "unsubscribe" if s.screen == Screen::Reader => Unsubscribe,
        "autoDraft" if s.screen == Screen::Reader => AutoDraft,
        "commands" => Show(Panel::Commands),
        "labels" => Show(Panel::Label),
        "move" => Show(Panel::Move),
        "remind" => Show(Panel::Remind),
        "drafts" => Show(Panel::LocalDrafts),
        "recover" => Recover,
        "preview" if list => {
            if let Some(job) = s.mail.features.jobs.iter().find(|j| j.id == id) {
                s.preview_schedule(job.clone());
            }
            return;
        }
        "cancel" if list && s.folder == Folder::Outbox => {
            if s.mail.features.jobs.iter().any(|j| {
                j.id == id && j.state != "running" && matches!(j.kind.as_str(), "send" | "draft")
            }) {
                s.service(iridium_types::Change::Cancel { id });
            }
            return;
        }
        "hit" if list && s.folder == Folder::Opens => {
            if let Some(hit) = id
                .parse::<usize>()
                .ok()
                .and_then(|i| s.mail.features.opens.get(i))
            {
                s.open_hit(&hit.clone());
            }
            return;
        }
        "week" if list && s.folder == Folder::Calendar => {
            s.week = match value {
                "today" => 0,
                "prev" => s.week - 1,
                "next" => s.week + 1,
                _ => return,
            };
            s.request_folder();
            return;
        }
        "rsvp" if list && s.folder == Folder::Calendar => {
            return s.respond_to(
                id,
                match value {
                    "accepted" => "accepted",
                    "declined" => "declined",
                    "tentative" => "tentative",
                    _ => return,
                },
            );
        }
        "setting" if list => {
            let Some((_, c, _, _)) = s
                .settings()
                .into_iter()
                .find(|(_, _, name, _)| *name == value)
            else {
                return;
            };
            c
        }
        "theme" if list => SetTheme(match value {
            "Light" => ColorScheme::Light,
            "Dark" => ColorScheme::Dark,
            _ => ColorScheme::System,
        }),
        "connect" if list => Connect,
        "accounts" if list => Show(Panel::Accounts),
        _ if s.screen == Screen::Compose
            && s.panel == Panel::None
            && !id.is_empty()
            && id == s.editor.source.local_id =>
        {
            match action.as_str() {
                "send" => Send(false),
                "save" => Save,
                "discard" => Discard,
                "attach" => Attach,
                "schedule" => Show(Panel::Schedule),
                "snippets" => Show(Panel::Snippets),
                _ => return,
            }
        }
        _ => return,
    };
    s.run(command, tx);
}

#[cfg(test)]
mod tests;
