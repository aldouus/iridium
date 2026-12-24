use super::*;

fn send(s: &mut State, action: &str, value: &str, id: &str) {
    let intent = serde_json::from_value(json!({"action":action,"value":value,"id":id})).unwrap();
    apply(s, intent, &mut Tx::default());
}

fn reader_action(s: &mut State, thread: &str, action: &str, value: &str, message: &str) {
    let intent = Intent {
        reader: thread.into(),
        action: action.into(),
        value: value.into(),
        id: message.into(),
        ..Intent::default()
    };
    apply(s, intent, &mut Tx::default());
}

#[test]
fn reader_controls_follow_the_visible_thread_and_ignore_stale_taps() {
    let mut s = State::demo();
    s.open(0);
    let first = s.active.clone();
    let view = &snapshot(&s)["reader"];
    assert_eq!(view["name"], "Alex Morgan");
    assert_eq!(view["address"], "alex.morgan@example.org");
    assert_eq!(view["previous"], false);
    assert_eq!(view["next"], true);
    assert!(!view.to_string().contains(&s.current().unwrap().last().body));
    reader_action(&mut s, &first, "step", "next", "");
    let second = s.active.clone();
    assert_ne!(first, second);
    reader_action(&mut s, &first, "act", "trash", "");
    reader_action(&mut s, &first, "reply", "all", "");
    reader_action(&mut s, &first, "comment", "Old thread", "");
    assert_eq!(page(&s), "reader");
    assert!(s.current().unwrap().has("INBOX"));
    assert!(s.mail.notes.is_empty());
    reader_action(&mut s, &second, "comment", "  Private note  ", "");
    assert_eq!(s.mail.notes[&second], ["Private note"]);
    assert_eq!(page(&s), "reader");
    reader_action(&mut s, &second, "act", "star", "");
    assert!(s.current().unwrap().has("STARRED"));
    reader_action(&mut s, &second, "step", "previous", "");
    assert_eq!(s.active, first);
    s.back();
    reader_action(&mut s, &first, "act", "archive", "");
    assert!(s.current().unwrap().has("INBOX"));
}

#[test]
fn reader_navigation_handles_unread_results_and_sync_reordering() {
    let mut s = State::demo();
    s.filter = crate::mail::Filter::Unread;
    let rows = s.rows();
    let next = s.mail.threads[rows[2]].id.clone();
    s.open(1);
    let current = s.active.clone();
    assert!(!s.rows().contains(&rows[1]));
    assert_eq!(neighbors(&s), (Some(rows[0]), Some(rows[2])));
    reader_action(&mut s, &current, "step", "next", "");
    assert_eq!(s.active, next);
    s.filter = crate::mail::Filter::All;
    s.mail.threads.swap(0, rows[2]);
    assert_eq!(neighbors(&s), (None, Some(1)));
    reader_action(&mut s, &next, "step", "previous", "");
    assert_eq!(s.active, next);
    reader_action(&mut s, &next, "step", "next", "");
    assert_eq!(s.active, s.mail.threads[1].id);
}

#[test]
fn message_menu_targets_the_selected_message_after_a_sync() {
    let mut s = State::demo();
    s.open(6);
    let thread = s.active.clone();
    let original = s.current().unwrap().messages[0].clone();
    s.ios.message_menu = Some(original.id.clone());
    assert_eq!(snapshot(&s)["reader"]["menu"], original.id);
    reader_action(&mut s, &thread, "menuShown", "", &original.id);
    assert!(snapshot(&s)["reader"]["menu"].is_null());
    reader_action(&mut s, &thread, "reply", "reply", "missing");
    assert_eq!(page(&s), "reader");
    s.mail.threads[6].messages.insert(
        0,
        Letter {
            id: "new".into(),
            ..Letter::default()
        },
    );
    reader_action(&mut s, &thread, "details", "", &original.id);
    assert!(s.detailed_headers.contains(&1));
    reader_action(&mut s, &thread, "reply", "forward", &original.id);
    assert_eq!(page(&s), "compose");
    assert!(s.editor.body.text.contains(&original.body));
}

#[test]
fn native_tabs_keep_context_and_do_not_export_private_state() {
    let mut s = State::demo();
    s.device.proof = "private-code-verifier".into();
    s.mail.threads[0].messages[0].body = "private-message-body".into();
    let mail = snapshot(&s);
    assert_eq!(mail["page"], "mail");
    assert!(!mail.to_string().contains("private-"));
    let id = mail["mail"]["rows"][0]["id"].as_str().unwrap();
    send(&mut s, "open", "", id);
    assert_eq!(snapshot(&s)["reader"]["id"], id);
    send(&mut s, "reply", "all", "");
    assert_eq!(page(&s), "compose");
    send(&mut s, "back", "", "");
    assert_eq!(page(&s), "reader");
    send(&mut s, "back", "", "");
    send(&mut s, "inbox", "Other", "Other");
    send(&mut s, "tab", "search", "");
    send(&mut s, "search", "is:unread", "");
    assert_eq!(snapshot(&s)["query"], "is:unread");
    send(&mut s, "tab", "calendar", "");
    let week = snapshot(&s)["calendar"]["week"].as_i64().unwrap();
    send(&mut s, "week", "next", "");
    assert!(s.week_start() > week);
    send(&mut s, "tab", "settings", "");
    assert!(snapshot(&s)["settings"].as_array().unwrap().len() > 5);
    send(&mut s, "theme", "Dark", "");
    assert_eq!(snapshot(&s)["theme"], "Dark");
    send(&mut s, "tab", "mail", "");
    assert_eq!(s.folder, Folder::Other);
}

#[test]
fn inbox_bar_tracks_enabled_splits_and_returns_to_the_selected_one() {
    let mut s = State::demo();
    let github = "from:github.com";
    s.set_split(github, true);
    s.mail.hide_empty = true;
    let splits = inbox_tabs(&s);
    assert_eq!(splits.len(), 3);
    assert_eq!(splits[0]["name"], "Important");
    assert_eq!(splits[0]["active"], true);
    assert_eq!(splits[1]["name"], "GitHub");
    assert_eq!(splits[1]["count"], 1);
    assert_eq!(splits[2]["name"], "Other");
    let id = splits[1]["id"].as_str().unwrap();
    send(&mut s, "inbox", "GitHub", id);
    assert_eq!(s.query, github);
    let state = snapshot(&s);
    assert_eq!(state["page"], "mail");
    assert_eq!(state["mail"]["splits"][1]["active"], true);
    assert_eq!(state["mail"]["rows"].as_array().unwrap().len(), 1);
    assert_eq!(state["mail"]["rows"][0]["sender"], "GitHub");

    send(&mut s, "tab", "search", "");
    send(&mut s, "search", github, "");
    assert!(inbox_tabs(&s).is_empty());
    send(&mut s, "inbox", "Other", "Other");
    assert_eq!(page(&s), "search");
    send(&mut s, "tab", "mail", "");
    assert_eq!(inbox_tabs(&s)[1]["active"], true);
    s.mail.threads.retain(|t| !t.matches_search(github));
    assert_eq!(inbox_tabs(&s)[1]["count"], 0);
    send(&mut s, "inbox", "Other", "Other");
    assert_eq!(inbox_tabs(&s).len(), 2);
    assert_eq!(inbox_tabs(&s)[1]["active"], true);
    s.set_split(github, false);
    s.set_split("is:unread", true);
    send(&mut s, "inbox", "GitHub", id);
    assert_eq!(s.folder, Folder::Other);
    s.choose(Folder::Starred);
    assert!(inbox_tabs(&s).is_empty());
}

#[test]
fn tab_cycles_the_native_inbox_in_the_saved_order() {
    use crate::splits::{CALENDAR_QUERY, InboxTab};
    use rune::{Key, KeyEvent, Mods};
    let cycle = |s: &mut State, shift| {
        s.key(
            &KeyEvent {
                key: Key::Tab,
                mods: Mods {
                    shift,
                    ..Mods::NONE
                },
            },
            &mut Tx::default(),
        )
    };
    let mut s = State::demo();
    let github = "from:github.com";
    s.set_split(github, true);
    s.move_split(
        &InboxTab::Query(github.into()),
        &InboxTab::Query(CALENDAR_QUERY.into()),
        false,
    );
    assert_eq!(inbox_tabs(&s)[1]["name"], "GitHub");
    assert!(cycle(&mut s, false));
    assert_eq!(s.query, github);
    assert!(cycle(&mut s, false));
    assert_eq!(s.query, CALENDAR_QUERY);
    assert!(cycle(&mut s, false));
    assert_eq!(s.folder, Folder::Other);
    assert!(cycle(&mut s, false));
    assert_eq!(s.folder, Folder::Important);
    assert!(cycle(&mut s, true));
    assert_eq!(s.folder, Folder::Other);
    s.mail.hide_empty = true;
    assert!(cycle(&mut s, true));
    assert_eq!(s.query, github);
    send(&mut s, "tab", "search", "");
    assert!(!cycle(&mut s, false));
    assert_eq!(page(&s), "search");
}

#[test]
fn calendar_inbox_is_separate_from_calendar_navigation() {
    let mut s = State::demo();
    let tabs = inbox_tabs(&s);
    assert_eq!(tabs[1]["name"], "Calendar");
    send(&mut s, "inbox", "Calendar", tabs[1]["id"].as_str().unwrap());
    assert_eq!(page(&s), "mail");
    assert_eq!(s.query, crate::splits::CALENDAR_QUERY);
    assert_eq!(inbox_tabs(&s)[1]["active"], true);
    send(&mut s, "tab", "calendar", "");
    assert!(inbox_tabs(&s).is_empty());
    send(&mut s, "tab", "mail", "");
    assert_eq!(inbox_tabs(&s)[1]["active"], true);
    send(&mut s, "inbox", "Important", "Important");
    s.set_split(crate::splits::CALENDAR_QUERY, false);
    assert_eq!(inbox_tabs(&s).len(), 2);
}

#[test]
fn completed_swipes_close_only_their_original_page() {
    let mut s = State::demo();
    s.open(0);
    let first = route(&s);
    s.open(1);
    let second = route(&s);
    assert_ne!(first, second);
    send(&mut s, "dismiss", "", &first);
    assert_eq!(route(&s), second);

    send(&mut s, "reply", "reply", "");
    let compose = route(&s);
    let editor = s.editor.source.local_id.clone();
    send(&mut s, "schedule", "", &editor);
    let schedule = snapshot(&s);
    assert_eq!(schedule["hasReader"], true);
    assert_eq!(schedule["editorID"], editor);
    assert!(schedule["draft"].is_null());
    send(&mut s, "dismiss", "", &compose);
    assert_eq!(page(&s), "timing");
    send(&mut s, "dismiss", "", schedule["route"].as_str().unwrap());
    assert_eq!(route(&s), compose);
    s.editor.body = TextEdit::new("Save on swipe");
    s.editor.pending_files = 1;
    assert_eq!(snapshot(&s)["attaching"], true);
    send(&mut s, "dismiss", "", &compose);
    assert_eq!(page(&s), "compose");
    s.editor.pending_files = 0;
    send(&mut s, "dismiss", "", &compose);
    assert_eq!(s.mail.local_drafts[0].body, "Save on swipe");
    assert_eq!(route(&s), second);
    send(&mut s, "dismiss", "", &compose);
    assert_eq!(route(&s), second);
    send(&mut s, "dismiss", "", &second);
    assert_eq!(page(&s), "mail");
    assert_eq!(snapshot(&s)["hasReader"], false);
}

#[test]
fn stale_swipes_and_late_send_do_nothing() {
    let mut s = State::demo();
    let id = s.current().unwrap().id.clone();
    send(&mut s, "act", "trash", "no-such-id");
    send(&mut s, "send", "", "");
    assert_eq!(s.current().unwrap().id, id);
    assert!(s.mail.queue.is_empty());
    let rows = s.rows();
    let other = s.mail.threads[rows[2]].id.clone();
    send(&mut s, "select", "", &id);
    send(&mut s, "range", "", &other);
    assert_eq!(s.selected.len(), 3);
    send(&mut s, "act", "archive", &other);
    assert!(s.rows().iter().any(|&i| s.mail.threads[i].id == id));
    assert!(!s.rows().iter().any(|&i| s.mail.threads[i].id == other));
}

#[test]
fn native_editor_shares_drafts_and_rejects_stale_changes() {
    let mut s = State::demo();
    send(&mut s, "compose", "", "");
    let id = s.editor.source.local_id.clone();
    let update = |s: &mut State, action: &str, field: &str, value: &str, revision| {
        let request = Intent {
            id: id.clone(),
            field: field.into(),
            action: action.into(),
            value: value.into(),
            cursor: value.len(),
            revision,
            ..Intent::default()
        };
        apply(s, request, &mut Tx::default());
    };
    update(&mut s, "edit", "To", "alex", 1);
    assert_eq!(snapshot(&s)["draft"]["field"], "To");
    let address = s.editor.recipients.options[0].1.clone();
    update(&mut s, "recipient", "", &address, 2);
    assert_eq!(s.editor.to.text, address);
    update(&mut s, "edit", "Subject", "Café", 3);
    update(&mut s, "edit", "Body", "See you at 11.\n\nÀ bientôt!", 5);
    update(&mut s, "edit", "Body", "Old text", 4);
    send(&mut s, "back", "", "");
    assert_eq!(s.mail.local_drafts[0].subject, "Café");
    assert_eq!(s.mail.local_drafts[0].body, "See you at 11.\n\nÀ bientôt!");
    send(&mut s, "compose", "", "");
    update(&mut s, "edit", "Body", "Wrong draft", 6);
    assert!(s.editor.body.text.is_empty());
    send(&mut s, "discard", "", &id);
    send(&mut s, "send", "", &id);
    assert_eq!(s.screen, Screen::Compose);
    assert!(s.mail.queue.is_empty());
    let current = s.editor.source.local_id.clone();
    send(&mut s, "discard", "", &current);
    assert_eq!(s.screen, Screen::List);
}

#[test]
fn formatted_body_keeps_its_formatting() {
    let mut s = State::demo();
    s.edit(crate::mail::Draft {
        rich: "<p><strong>Keep this</strong></p>".into(),
        ..Default::default()
    });
    assert!(snapshot(&s)["draft"].is_null());
    let request = Intent {
        id: s.editor.source.local_id.clone(),
        action: "edit".into(),
        field: "Body".into(),
        value: "Plain text".into(),
        revision: 1,
        ..Default::default()
    };
    apply(&mut s, request, &mut Tx::default());
    assert!(s.editor.draft().rich.contains("Keep this"));
}

#[test]
fn event_response_updates_the_correct_invitation() {
    let mut s = State::demo();
    send(&mut s, "tab", "calendar", "");
    let id = s.mail.events[1].id.clone();
    send(&mut s, "rsvp", "accepted", &id);
    let events = &snapshot(&s)["calendar"]["events"];
    assert_eq!(events[1]["guests"][1]["response"], "accepted");
    assert_ne!(events[0]["guests"][1]["response"], "accepted");
    send(&mut s, "rsvp", "unexpected", &id);
    assert_eq!(s.mail.events[1].invitation().unwrap().response, "accepted");
}

#[test]
fn hidden_tabs_never_receive_a_message_body_or_an_attachment() {
    let mut s = State::demo();
    s.editor.source.files.push(crate::demo::guest_list());
    s.device.session = "private-session-token".into();
    s.device.proof = "private-proof".into();
    s.device.account = "private-account-id".into();
    s.mail.threads[0].messages[0].body = "private-message-body".into();
    let file = s.editor.source.files[0].data.clone();
    for target in ["mail", "search", "settings"] {
        tab(&mut s, target);
        let wire = snapshot(&s).to_string();
        assert!(!wire.contains("private-"));
        assert!(!wire.contains(&*file));
    }
    s.device.identity.accounts.push(iridium_types::Account {
        id: "private-account-id".into(),
        email: "test@example.org".into(),
        name: "Test".into(),
        picture: "private-photo-url".into(),
    });
    send(&mut s, "accounts", "", "");
    assert_eq!(snapshot(&s)["accounts"][0]["email"], "test@example.org");
    assert!(!snapshot(&s).to_string().contains("private-"));
    send(&mut s, "switch", "unknown@example.org", "");
    assert_eq!(page(&s), "accounts");
    send(&mut s, "exchange", "obsolete-code", "");
    assert_eq!(page(&s), "accounts");
    assert!(!snapshot(&s).to_string().contains("private-"));
    send(&mut s, "back", "", "");
    assert_eq!(page(&s), "settings");
}

#[test]
fn drafts_use_the_recipient_for_the_avatar() {
    let mut s = State::demo();
    s.choose(Folder::Drafts);
    let i = s.rows()[0];
    let message = s.mail.threads[i].messages.last_mut().unwrap();
    message.to = "\"Morgan, Alex\" <alex@example.org>".into();
    let mail = mailbox(&s);
    assert_eq!(mail["rows"][0]["sender"], "Morgan, Alex");
    assert_eq!(mail["rows"][0]["draft"], true);
    assert_eq!(mail["rows"][0]["domain"], "");
}

#[test]
fn native_time_input_previews_only_the_current_picker() {
    let mut s = State::demo();
    s.compose("reply");
    let editor = s.editor.source.local_id.clone();
    send(&mut s, "remind", "", &editor);
    let id = timing::snapshot(&s)["id"].as_str().unwrap().to_owned();
    send(&mut s, "timeInput", "tomorrow at 3pm", "stale");
    assert_eq!(timing::snapshot(&s)["phrase"], "");
    send(&mut s, "timeInput", "tomorrow at", &id);
    assert!(timing::snapshot(&s)["parsed"].is_null());
    send(&mut s, "timeInput", "tomorrow at 3pm", &id);
    assert_eq!(
        timing::snapshot(&s)["parsed"],
        crate::mail::when("tomorrow at 3pm").unwrap()
    );
    assert!(s.editor.source.reminder.is_none());
    send(&mut s, "back", "", &id);
    send(&mut s, "schedule", "", &editor);
    assert_eq!(timing::snapshot(&s)["phrase"], "");
}

#[test]
fn native_times_apply_to_the_right_message_and_condition() {
    for (mode, cancel_on_reply) in [("ifNoReply", true), ("regardless", false)] {
        let mut s = State::demo();
        s.compose("reply");
        let draft = s.editor.source.local_id.clone();
        send(&mut s, "remind", "", &draft);
        let reminder = timing::snapshot(&s)["id"].as_str().unwrap().to_owned();
        let due = now() + 3600;
        send(&mut s, mode, &due.to_string(), &reminder);
        assert_eq!(s.editor.source.reminder, Some((due, cancel_on_reply)));
        send(&mut s, "remind", "", &draft);
        send(&mut s, "removeReminder", "", &reminder);
        assert!(s.editor.source.reminder.is_none());
        send(&mut s, "schedule", "", &draft);
        let schedule = timing::snapshot(&s);
        let id = schedule["id"].as_str().unwrap();
        assert_eq!(schedule["canChoose"], true);
        assert!(schedule["presets"].as_array().unwrap().len() >= 4);
        let count = s.mail.features.jobs.len();
        send(&mut s, mode, &due.to_string(), &reminder);
        send(&mut s, mode, "0", id);
        assert_eq!(s.mail.features.jobs.len(), count);
        assert_eq!(page(&s), "timing");
        send(&mut s, mode, &due.to_string(), id);
        assert_eq!(s.mail.features.jobs.len(), count + 1);
        let job = s
            .mail
            .features
            .jobs
            .iter()
            .find(|j| j.due == due && j.kind == "send")
            .unwrap();
        assert_eq!(job.cancel_on_reply, cancel_on_reply);
        assert!(s.mail.queue.is_empty());
    }
}

#[test]
fn native_reminder_can_be_removed_from_a_conversation() {
    let mut s = State::demo();
    s.open(0);
    let id = s.active.clone();
    send(&mut s, "remind", "", "");
    let key = timing::snapshot(&s)["id"].as_str().unwrap().to_owned();
    let due = now() + 900;
    send(&mut s, "ifNoReply", &due.to_string(), &key);
    assert_eq!(page(&s), "mail");
    s.open_id(id.clone());
    assert!(!s.current().unwrap().has("INBOX"));
    send(&mut s, "remind", "", "");
    assert_eq!(timing::snapshot(&s)["due"], due);
    send(&mut s, "removeReminder", "", &key);
    assert_eq!(page(&s), "mail");
    assert!(s.mail.threads.iter().any(|t| t.id == id && t.has("INBOX")));
}
