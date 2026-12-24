use super::*;
mod inbox;
mod pdf;
mod reading;
mod split_inbox;
use crate::{
    mail::*,
    state::{Action, Screen},
};
use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD as B64};
use rune::{Env, Key, KeyEvent, Mods, Runtime};
#[cfg(target_arch = "wasm32")]
use wasm_bindgen_test::wasm_bindgen_test as test;
#[cfg(target_arch = "wasm32")]
wasm_bindgen_test::wasm_bindgen_test_configure!(run_in_node_experimental);

#[test]
fn ui_and_mail_fonts_resolve_without_installed_fonts() {
    use rune::text::TextSystem;
    let spec = spec();
    #[cfg(target_arch = "wasm32")]
    let text = TextSystem::for_window(spec.fonts, spec.families);
    #[cfg(not(target_arch = "wasm32"))]
    let text = TextSystem::with_config(
        rune::text::FontConfig::new()
            .fonts(spec.fonts)
            .families(spec.families.0, spec.families.1)
            .system_fonts(false),
    );
    assert_eq!(
        text.resolved_family(ui::ui_font(14., 400.).family)
            .as_deref(),
        Some("PP Neue Corp")
    );
    assert_eq!(
        text.resolved_family(rune::Family::Sans).as_deref(),
        Some("Inter")
    );
}

pub(crate) fn runtime(size: (f32, f32)) -> Runtime<State> {
    let mut spec = spec();
    spec.setup = None;
    let mut rt = app(spec)
        .strict_keys(true)
        .headless_runtime(size, Env::new(false, 1.));
    rt.frame(0.);
    rt
}

#[cfg(target_os = "macos")]
#[test]
fn titlebar_keeps_window_controls_clear_and_tracks_full_screen() {
    for width in [390., 1440.] {
        let mut rt = runtime((width, 900.));
        let height = rt.chrome_insets().height;
        assert!(height >= 28.);
        let (_, center) = rt.find("titlebar").unwrap();
        assert_eq!(center, height / 2.);
        let (_, windowed) = rt.find("header").unwrap();
        assert!(rt.find("folders").unwrap().1 >= height + 20.);
        assert!(rt.find("search").unwrap().1 >= height + 15.);

        rt.set_full_screen(true);
        rt.frame(0.);
        assert!(rt.find("titlebar").is_none());
        let (_, full) = rt.find("header").unwrap();
        assert_eq!(windowed - full, height);
        rt.set_full_screen_top_inset(52.);
        rt.frame(0.);
        assert_eq!(rt.find("header").unwrap().1, full + 52.);
        rt.set_full_screen_top_inset(0.);
        rt.set_full_screen(false);
        rt.frame(0.);
        assert_eq!(rt.find("header").unwrap().1, windowed);
    }
}
fn click(rt: &mut Runtime<State>, key: &str) {
    rt.click(key);
}
fn choose_from_drawer(rt: &mut Runtime<State>, name: &str) {
    click(rt, "folders");
    let i = rt
        .state
        .folders
        .iter()
        .position(|entry| entry.name == name)
        .unwrap();
    click(rt, &format!("folder-{i}"));
}
fn shift_click(rt: &mut Runtime<State>, key: &str) {
    rt.physical_input(rune::PhysicalInput::Modifiers(Mods::SHIFT));
    click(rt, key);
    rt.physical_input(rune::PhysicalInput::Modifiers(Mods::NONE));
}
fn press(rt: &mut Runtime<State>, k: Key) {
    rt.key(k.into());
    rt.frame(1. / 60.);
}
fn chord(rt: &mut Runtime<State>, key: Key, cmd: bool, shift: bool) {
    rt.key(KeyEvent {
        key,
        mods: Mods {
            cmd,
            shift,
            ..Mods::NONE
        },
    });
    rt.frame(1. / 60.);
}
#[test]
fn shortcut_contexts() {
    let mut rt = runtime((1440., 900.));
    type_text(&mut rt, "j");
    let n = rt.state.rows().len();
    chord(&mut rt, Key::Command('a'), true, false);
    assert_eq!(rt.state.selected.len(), n - 1);
    chord(&mut rt, Key::Command('a'), true, true);
    assert_eq!(rt.state.selected.len(), n);
    press(&mut rt, Key::Escape);
    press(&mut rt, Key::Tab);
    assert_eq!(rt.state.folder, Folder::Search);
    assert_eq!(rt.state.query, crate::splits::CALENDAR_QUERY);
    chord(&mut rt, Key::Tab, false, true);
    assert_eq!(rt.state.folder, Folder::Important);
    type_text(&mut rt, "gl");
    assert_eq!(rt.state.panel, Panel::JumpLabel);
    press(&mut rt, Key::Escape);
    type_text(&mut rt, "0");
    assert_eq!(rt.state.day, Some(0));
    type_text(&mut rt, "=");
    assert_eq!(rt.state.day, Some(1));
    type_text(&mut rt, "2");
    assert_eq!(rt.state.day, None);
    chord(&mut rt, Key::Command('a'), true, true);
    assert_eq!(rt.state.panel, Panel::Availability);
    press(&mut rt, Key::Escape);
    type_text(&mut rt, "gi");
    press(&mut rt, Key::Enter);
    chord(&mut rt, Key::Text("R".into()), false, true);
    assert!(rt.state.detached);
    chord(&mut rt, Key::Command('s'), true, true);
    type_text(&mut rt, "subject");
    assert!(rt.state.editor.subject.text.contains("subject"));
    chord(&mut rt, Key::Command('m'), true, true);
    chord(&mut rt, Key::Command('b'), true, false);
    type_text(&mut rt, "word");
    let draft = rt.state.editor.draft();
    assert!(draft.rich.contains("word"), "{:?}", draft.rich);
    let data = B64
        .decode(mime::encode(&draft, "formatted@example.org", &Default::default(), None).unwrap())
        .unwrap();
    let message = mail_parser::MessageParser::default()
        .parse(data.as_slice())
        .unwrap();
    let rich = message.body_html(0).unwrap();
    assert!(
        rich.contains("word")
            && (rich.contains("<strong>") || rich.contains("<b>") || rich.contains("font-weight")),
        "{rich}"
    );
    chord(&mut rt, Key::Command('d'), true, false);
    assert_eq!(rt.state.screen, Screen::Reader);
    chord(&mut rt, Key::Command('d'), true, false);
    assert_eq!(rt.state.editor.body.text, "word");
    assert!(!rt.state.editor.body.marks().is_empty());
}
#[test]
fn keyboard_reference_and_settings_are_searchable() {
    for w in [390., 1440.] {
        let mut rt = runtime((w, 844.));
        chord(&mut rt, Key::Command('/'), true, true);
        assert_immediate(&rt, "dialog-Shortcuts");
        type_text(&mut rt, "underline");
        assert_eq!(
            rt.state.choices(),
            vec![("Underline".to_owned(), "⌘ U".to_owned())]
        );
        press(&mut rt, Key::Escape);
        chord(&mut rt, Key::Command('k'), true, false);
        type_text(&mut rt, "auto bcc");
        press(&mut rt, Key::Enter);
        assert_immediate(&rt, "dialog-Delivery");
        assert!(rt.find("field-3").is_some());
    }
}
#[test]
fn sender_actions_only_apply_to_new_incoming_messages_once() {
    let mut mail = Mailbox::default();
    let mut t = demo::mailbox().threads[0].clone();
    let m = t.messages.last_mut().unwrap();
    m.from = "Sender <sender@example.org>".into();
    m.sent = false;
    m.draft = false;
    m.date = 100;
    t.labels.insert("INBOX".into());
    mail.rules.push(Rule {
        since: 100,
        sender: "sender@example.org".into(),
        label: "Alerts".into(),
        archive: true,
        draft: true,
    });
    mail.merge(vec![t.clone()], &[]);
    assert!(mail.queue.is_empty());
    let m = t.messages.last_mut().unwrap();
    m.id = "new-message".into();
    m.date = 101;
    mail.merge(vec![t.clone()], &[]);
    assert_eq!(mail.queue.len(), 2);
    assert!(mail.threads[0].has("Iridium/Alerts"));
    assert!(mail.belongs(&mail.threads[0], Folder::AutoArchived));
    assert!(!mail.threads[0].has("INBOX"));
    mail.merge(vec![t], &[]);
    assert_eq!(mail.queue.len(), 2);
}
#[test]
fn reminders_archive_return_and_respect_replies() {
    let mut rt = runtime((1440., 900.));
    type_text(&mut rt, "jh");
    assert!(rt.state.if_no_reply);
    press(&mut rt, Key::Tab);
    assert!(!rt.state.if_no_reply);
    let id = rt.state.current().unwrap().id.clone();
    rt.state.reminders(Some(now() + 100));
    let t = rt
        .state
        .mail
        .threads
        .iter_mut()
        .find(|t| t.id == id)
        .unwrap();
    assert!(!t.has("INBOX"));
    t.labels.insert("INBOX".into());
    t.messages.push(Letter {
        date: now(),
        ..Letter::default()
    });
    rt.state.mail.features.jobs[0].created = now() - 1;
    rt.state.cancel_answered_reminders();
    assert_eq!(rt.state.mail.features.jobs.len(), 1);
    rt.state.mail.features.jobs[0].due = now() - 1;
    rt.frame(1.);
    assert_eq!(rt.state.mail.features.jobs[0].state, "fired");
    assert_eq!(rt.state.mail.threads[0].id, id);
    assert!(rt.state.mail.threads[0].reminded_at > 0);
    rt.state.show(Panel::Remind);
    assert!(rt.state.if_no_reply);
    rt.state.cursor = 0;
    rt.state.reminders(Some(now() + 100));
    rt.state.mail.features.jobs[0].created = rt.state.mail.threads[0].last().date - 1;
    rt.state.mail.threads[0].labels.insert("INBOX".into());
    rt.state.cancel_answered_reminders();
    assert!(rt.state.mail.features.jobs.is_empty());
    assert!(rt.state.mail.threads[0].has("INBOX"));
}

#[test]
fn scheduled_preview_edit_reschedule_and_restore() {
    for size in [(1440., 900.), (390., 844.)] {
        let mut rt = runtime(size);
        type_text(&mut rt, "r");
        rt.state.editor.body.insert("Schedule test");
        rt.state.editor.source.files.push(demo::guest_list());
        chord(&mut rt, Key::Command('l'), true, true);
        assert!(rt.state.if_no_reply);
        assert!(!rt.state.smart_times.is_empty());
        let due = rt.state.smart_times[0].1;
        click(&mut rt, "choice-4");
        let job = rt.state.mail.features.jobs.last().unwrap().clone();
        assert_eq!(job.due, due);
        assert!(job.cancel_on_reply);
        rt.state.choose(Folder::Outbox);
        rt.frame(0.);
        click(&mut rt, &format!("scheduled-{}", job.id));
        assert_immediate(&rt, "edit-scheduled");
        click(&mut rt, "reschedule");
        press(&mut rt, Key::Tab);
        click(&mut rt, "choice-1");
        let updated = rt.state.mail.features.jobs.last().unwrap();
        assert!(!updated.cancel_on_reply);
        assert!((updated.due - now() - 7200).abs() < 5);
        click(&mut rt, &format!("scheduled-{}", job.id));
        click(&mut rt, "cancel-scheduled");
        rt.state.choose(Folder::Drafts);
        rt.frame(0.);
        click(&mut rt, &format!("restored-{}", job.id));
        click(&mut rt, "edit-scheduled");
        assert_eq!(rt.state.screen, Screen::Compose);
        assert!(rt.state.editor.body.text.contains("Schedule test"));
        assert_eq!(rt.state.editor.source.files.len(), 1);
        assert!(!rt.state.mail.features.jobs.iter().any(|j| j.id == job.id));
    }
}

#[test]
fn draft_reminder_waits_for_send() {
    let mut rt = runtime((1440., 900.));
    type_text(&mut rt, "c");
    type_text(&mut rt, "person@example.org");
    chord(&mut rt, Key::Command('h'), true, true);
    press(&mut rt, Key::Enter);
    assert_eq!(rt.state.screen, Screen::Compose);
    assert!(rt.state.editor.source.reminder.is_some());
    let count = rt.state.mail.features.jobs.len();
    chord(&mut rt, Key::Command('z'), true, true);
    assert_eq!(rt.state.mail.features.jobs.len(), count + 1);
    assert!(
        rt.state
            .mail
            .features
            .jobs
            .iter()
            .any(|j| j.thread == rt.state.mail.threads[0].id)
    );
}
#[test]
fn delivery_defaults_and_undo() {
    let mut s = State::demo();
    s.mail.signature = "Signature".into();
    s.mail.auto_bcc = "copy@example.org".into();
    s.mail.exclude_bcc = "internal.example".into();
    s.compose("new");
    assert!(s.editor.body.text.ends_with("Signature"));
    s.editor.to = rune::TextEdit::new("user@internal.example");
    let mut d = s.editor.draft();
    s.apply_bcc(&mut d);
    assert!(d.bcc.is_empty());
    s.editor.to = rune::TextEdit::new("user@external.example");
    s.device.session = "test".into();
    s.deliver(false, true, None);
    assert!(
        matches!(&s.mail.queue.front().unwrap().op,Operation::Deliver{draft,..} if draft.bcc=="copy@example.org")
    );
    s.undo();
    assert_eq!(s.screen, Screen::Compose);
    assert!(s.mail.queue.is_empty());
}
#[test]
fn recipient_suggestions() {
    for size in [(1440., 900.), (390., 844.)] {
        let mut rt = runtime(size);
        type_text(&mut rt, "ca");
        assert_immediate(&rt, "recipient-0");
        let second = rt.state.editor.recipients.options[1].1.clone();
        press(&mut rt, Key::Down);
        press(&mut rt, Key::Enter);
        assert_eq!(rt.state.editor.to.text, second);
        assert!(rt.find("recipient-0").is_none());
        click(&mut rt, "Cc");
        type_text(&mut rt, "one@place.test, ksen");
        assert_immediate(&rt, "recipient-0");
        let email = rt.state.editor.recipients.options[0].1.clone();
        click(&mut rt, "recipient-0");
        assert_eq!(rt.state.editor.cc.text, format!("one@place.test, {email}"));
        click(&mut rt, "Bcc");
        type_text(&mut rt, "mor");
        press(&mut rt, Key::Escape);
        assert_eq!(rt.state.screen, Screen::Compose);
        assert!(rt.find("recipient-0").is_none());
        rt.state.mail.autocomplete = true;
        type_text(&mut rt, "g");
        press(&mut rt, Key::Tab);
        assert!(rt.state.editor.bcc.text.contains('@'));
    }
}

#[test]
fn detached_recipient_suggestions() {
    let mut rt = runtime((1440., 900.));
    chord(&mut rt, Key::Text("C".into()), false, true);
    assert!(rt.state.detached);
    click(&mut rt, "To");
    type_text(&mut rt, "alex");
    click(&mut rt, "recipient-0");
    assert!(rt.state.editor.to.text.contains('@'));
    click(&mut rt, "Cc");
    type_text(&mut rt, "alex");
    assert!(rt.find("recipient-0").is_none());
    click(&mut rt, "Bcc");
    type_text(&mut rt, "ks");
    assert_immediate(&rt, "recipient-0");
    press(&mut rt, Key::Tab);
    assert!(rt.find("recipient-0").is_none());
}

fn type_text(rt: &mut Runtime<State>, s: &str) {
    for c in s.chars() {
        press(rt, Key::Text(c.to_string()))
    }
}

fn assert_immediate(rt: &Runtime<State>, key: &str) {
    assert!(
        rt.find(key).is_some(),
        "{key} is missing from the first frame"
    );
    for e in rt.elements() {
        assert!(
            !e.exiting
                && !e.flying
                && !e.moving
                && !e.revealing
                && (e.opacity == 1.
                    || (e.opacity == 0.
                        && (e.path.contains("/download-file-")
                            || e.path.contains("/preview-pdf/bars/bar-")
                            || e.path.contains("/split-settings")
                            || e.path.contains("/split-tools")
                            || e.path.contains("/header-actions-")
                            || e.path.contains("/header-carets-"))))
                && e.scale == 1.
                && e.blur == 0.,
            "{key}: {} is still transitioning (exiting={}, moving={}, opacity={})",
            e.path,
            e.exiting,
            e.moving,
            e.opacity
        );
    }
}

#[test]
fn command_menu_opens_and_closes_immediately() {
    for size in [(1440., 900.), (390., 844.)] {
        let mut rt = runtime(size);
        rt.key(KeyEvent {
            key: Key::Text("k".into()),
            mods: Mods {
                cmd: true,
                ..Mods::NONE
            },
        });
        rt.frame(1. / 60.);
        assert_immediate(&rt, "dialog-Commands");
        let [left, top, width, _] = rt.find_by_role("dialog", "Iridium Command").unwrap().rect;
        let (x, y) = rt.find("close").unwrap();
        assert_eq!(left + width - x, y - top);
        let title = rt
            .elements()
            .into_iter()
            .find(|e| e.text.as_deref() == Some("Iridium Command"))
            .unwrap();
        assert_eq!(title.rect[0] - left, if size.0 < 680. { 16. } else { 28. });
        assert!(
            rt.elements()
                .iter()
                .any(|e| e.focused && e.key.as_deref() == Some("input"))
        );
        press(&mut rt, Key::Down);
        assert_immediate(&rt, "choice-1");
        type_text(&mut rt, "remind");
        assert_immediate(&rt, "choice-0");
        press(&mut rt, Key::Enter);
        assert_immediate(&rt, "dialog-Remind");
        press(&mut rt, Key::Escape);
        assert_immediate(&rt, "row-0");
        assert!(rt.find("overlay").is_none());
        click(
            &mut rt,
            if size.0 < 680. {
                "bottom-Command"
            } else {
                "more"
            },
        );
        assert_immediate(&rt, "dialog-Commands");
        click(&mut rt, "close");
        assert_immediate(&rt, "row-0");
        assert!(rt.find("overlay").is_none());
    }
}

#[test]
fn pages_and_dialog_switches_are_immediate() {
    let mut rt = runtime((1440., 900.));
    press(&mut rt, Key::Enter);
    assert_immediate(&rt, "letter-0");
    press(&mut rt, Key::Enter);
    assert_immediate(&rt, "body");
    press(&mut rt, Key::Escape);
    assert_immediate(&rt, "letter-0");
    press(&mut rt, Key::Escape);
    assert_immediate(&rt, "row-0");
    type_text(&mut rt, "gc");
    assert_immediate(&rt, "today");
    type_text(&mut rt, ",");
    assert_immediate(&rt, "settings-sidebar");
    assert!(rt.find("overlay").is_none());
    press(&mut rt, Key::Enter);
    assert_immediate(&rt, "dialog-Accounts");
    press(&mut rt, Key::Escape);
    assert_immediate(&rt, "today");
}

#[cfg_attr(not(target_arch = "wasm32"), tokio::test)]
#[cfg_attr(target_arch = "wasm32", test)]
async fn drawer_shows_the_current_google_photo_or_the_account_initial() {
    use futures::StreamExt;

    for width in [390., 1440.] {
        let mut rt = runtime((width, 844.));
        let url = "https://lh3.googleusercontent.com/a/portrait";
        rt.state.net.loading = true;
        rt.state.device.session = "fixture".into();
        rt.state.device.account = "work".into();
        rt.state.device.identity.accounts = vec![
            iridium_types::Account {
                id: "home".into(),
                email: "home@example.org".into(),
                ..Default::default()
            },
            iridium_types::Account {
                id: "work".into(),
                email: "work@example.org".into(),
                picture: url.into(),
                ..Default::default()
            },
        ];
        let (wake, mut ready) = futures::channel::mpsc::unbounded();
        rt.state.images = Some(std::sync::Arc::new(rune::ImageCache::new(
            std::sync::Arc::new(move || {
                let _ = wake.unbounded_send(());
            }),
        )));
        rt.state.account_photo = Some(remote_images::AccountPhoto {
            url: url.into(),
            file: None,
        });
        click(&mut rt, "folders");
        rt.settle_all();
        rt.frame(0.);
        assert!(rt.find("account-initial").is_some());
        assert!(rt.find("account-photo").is_none());
        rt.state.account_photo.as_mut().unwrap().file = Some(demo::logo());
        rt.invalidate();
        rt.frame(0.);
        if rt.find("account-photo").is_none() {
            ready.next().await.unwrap();
            rt.invalidate();
            rt.frame(0.);
        }
        assert!(rt.find("account-initial").is_none());
        let (x, y) = rt.find("account-photo").unwrap();
        rt.pointer_down(x, y);
        rt.pointer_up(x, y);
        rt.frame(0.);
        assert_eq!(rt.state.panel, Panel::Accounts);
        press(&mut rt, Key::Escape);
        rt.state.device.account = "home".into();
        click(&mut rt, "folders");
        assert!(rt.find("account-photo").is_none());
        assert!(
            rt.elements()
                .iter()
                .any(|e| e.key.as_deref() == Some("account-initial")
                    && e.text.as_deref() == Some("H"))
        );
    }
}

fn backdrop(rt: &Runtime<State>) -> ([f32; 4], rune::Color) {
    let mut overlays = rt
        .elements()
        .into_iter()
        .filter(|e| e.key.as_deref() == Some("overlay"));
    let layer = overlays.next().unwrap();
    assert!(
        overlays.next().is_none(),
        "The dialog should dim the app once."
    );
    (layer.rect, layer.fill)
}

#[test]
fn hamburger_opens_the_drawer_at_the_left_edge() {
    for w in [390., 1440.] {
        let mut rt = runtime((w, 844.));
        chord(&mut rt, Key::Text("k".into()), true, false);
        let command_backdrop = backdrop(&rt);
        assert!(command_backdrop.1.a > 0.);
        press(&mut rt, Key::Escape);
        rt.state
            .mail
            .labels
            .insert("Label_5".into(), "Clients/Design Team".into());
        let (x, y) = rt.find("folders").unwrap();
        rt.pointer_move(x, y);
        rt.pointer_down(x, y);
        rt.pointer_up(x, y);
        rt.frame(0.);
        let drawer_x =
            |rt: &Runtime<State>| rt.find_by_role("navigation", "Mailboxes").unwrap().rect[0];
        rt.frame(0.01);
        let start = drawer_x(&rt);
        assert!(
            start < 0.,
            "The drawer should enter from the left, x={start}"
        );
        for _ in 0..9 {
            rt.frame(0.01);
        }
        let middle = drawer_x(&rt);
        assert!(start < middle && middle < 0., "At 100 ms, x={middle}");
        let header = rt
            .elements()
            .into_iter()
            .find(|e| e.key.as_deref() == Some("mail-accounts"))
            .unwrap();
        assert_eq!(header.opacity, 1.);
        assert_eq!(header.rect[0], middle);
        for _ in 0..9 {
            rt.frame(0.01);
        }
        assert!(drawer_x(&rt) < 0., "The drawer finished before 200 ms.");
        rt.frame(0.01);
        assert_eq!(backdrop(&rt), command_backdrop);
        assert!(rt.find("dialog-Folders").is_none());
        let rect = rt.find_by_role("navigation", "Mailboxes").unwrap().rect;
        assert_eq!(rect[0], 0.);
        assert_eq!(rect[1] + rect[3], 844.);
        click(&mut rt, "drawer-other");
        assert_eq!(rt.state.folder, Folder::Other);
        assert!(rt.find("mailbox-drawer").is_none());
        click(&mut rt, "folders");
        press(&mut rt, Key::Down);
        press(&mut rt, Key::Enter);
        assert_eq!(rt.state.folder, Folder::Starred);
        press(&mut rt, Key::Left);
        rt.pointer_down(w - 12., 200.);
        rt.pointer_up(w - 12., 200.);
        rt.frame(0.);
        assert_eq!(rt.state.panel, Panel::None);
        assert!(rt.find("overlay").is_none());
        assert_eq!(rt.state.screen, Screen::List);
        assert_eq!(rt.state.folder, Folder::Starred);
        click(&mut rt, "folders");
        let index = rt
            .state
            .folders
            .iter()
            .position(|e| e.name == "Design Team")
            .unwrap();
        assert_eq!(rt.state.folders[index].depth, 1);
        click(&mut rt, &format!("folder-{index}"));
        assert_eq!(rt.state.query, "label:\"Clients/Design Team\"");
        click(&mut rt, "folders");
        click(&mut rt, "mail-accounts");
        assert_eq!(rt.state.panel, Panel::Accounts);
    }
}

#[test]
fn mailbox_drawer_closes_only_after_the_pointer_leaves_it() {
    for width in [390., 1440.] {
        let mut rt = runtime((width, 844.));
        click(&mut rt, "folders");
        rt.pointer_move(300., 156.);
        for _ in 0..15 {
            rt.frame(1. / 60.);
        }
        assert_eq!(rt.state.panel, Panel::Folders);
        for key in ["mail-accounts", "drawer-other", "folder-2"] {
            let (x, y) = rt.find(key).unwrap();
            rt.pointer_move(x, y);
            rt.frame(1. / 60.);
            assert_eq!(rt.state.panel, Panel::Folders);
        }
        rt.pointer_move(width - 10., 160.);
        rt.frame(1. / 60.);
        assert_eq!(rt.state.panel, Panel::None);
        assert!(rt.find("overlay").is_none());
        assert!(rt.find("mailbox-drawer").is_none());
        assert_immediate(&rt, "row-0");
        press(&mut rt, Key::Left);
        assert_eq!(rt.state.panel, Panel::Folders);
        press(&mut rt, Key::Escape);
        assert_eq!(rt.state.panel, Panel::None);
        click(&mut rt, "folders");
        rt.pointer_move(width - 10., 200.);
        rt.frame(1. / 60.);
        assert_eq!(rt.state.panel, Panel::None);
        press(&mut rt, Key::Left);
        rt.pointer_move(55., 145.);
        rt.frame(1. / 60.);
        rt.pointer_leave();
        rt.frame(1. / 60.);
        assert_eq!(rt.state.panel, Panel::None);
    }
}

#[test]
fn mailbox_drawer_stays_open_after_a_tap_and_closes_on_an_outside_tap() {
    let mut rt = runtime((390., 844.));
    rt.set_touch_controls(true);
    let (x, y) = rt.find("folders").unwrap();
    rt.touch(1, rune::TouchPhase::Started, x, y, 0.);
    rt.touch(1, rune::TouchPhase::Ended, x, y, 0.05);
    for _ in 0..15 {
        rt.frame(1. / 60.);
    }
    assert_eq!(rt.state.panel, Panel::Folders);
    rt.touch(2, rune::TouchPhase::Started, 378., 210., 0.4);
    rt.touch(2, rune::TouchPhase::Ended, 378., 210., 0.45);
    rt.frame(1. / 60.);
    assert_eq!(rt.state.panel, Panel::None);
    assert_eq!(rt.state.screen, Screen::List);
}

#[test]
fn mail_and_calendar_use_the_full_width_without_a_left_toolbar() {
    for width in [720., 1440.] {
        let mut rt = runtime((width, 900.));
        for key in ["command", "mail", "calendar"] {
            assert!(rt.find(key).is_none());
        }
        let elements = rt.elements();
        let rect = |key: &str| {
            elements
                .iter()
                .find(|e| e.key.as_deref() == Some(key))
                .unwrap()
                .rect
        };
        let header = rect("header");
        assert_eq!(header[0], 0.);
        let end = if width >= 1030. {
            rect("context")[0] - 1.
        } else {
            width
        };
        assert!((header[2] - end).abs() < 0.1);
        choose_from_drawer(&mut rt, "Calendar");
        assert_eq!(rt.state.folder, Folder::Calendar);
        assert!(rt.find("today").is_some());
        click(&mut rt, "folders");
        click(&mut rt, "drawer-important");
        assert_eq!(rt.state.folder, Folder::Important);
        assert!(rt.find("row-0").is_some());
    }
}

#[test]
fn settings_uses_the_sidebar_and_keeps_the_inbox_visible() {
    for width in [1440., 960., 390.] {
        let mut rt = runtime((width, 900.));
        assert!(rt.find("chat").is_none());
        if width < 680. {
            click(&mut rt, "bottom-Settings");
        } else if width < 1030. {
            choose_from_drawer(&mut rt, "Settings");
        } else {
            click(&mut rt, "settings");
        }
        rt.frame(0.);
        assert_immediate(&rt, "settings-sidebar");
        assert!(rt.find("overlay").is_none());
        assert!(rt.find("context").is_none());
        if width >= 880. {
            assert!(rt.find("settings-sidebar").unwrap().0 > rt.find("row-0").unwrap().0);
        }
        let image_setting = rt
            .state
            .settings()
            .iter()
            .position(|(_, cmd, ..)| matches!(cmd, commands::Command::Set("images")))
            .unwrap();
        let image_key = format!("setting-{image_setting}");
        assert_eq!(rt.state.settings()[image_setting].3, "On");
        let legacy: cache::Device = serde_json::from_str(r#"{"hide_side":true}"#).unwrap();
        assert!(!legacy.block_external_images);
        click(&mut rt, &image_key);
        assert_eq!(rt.state.settings()[image_setting].3, "Off");
        let saved = serde_json::to_string(&rt.state.device).unwrap();
        let restored: cache::Device = serde_json::from_str(&saved).unwrap();
        assert!(restored.block_external_images);
        click(&mut rt, &image_key);
        assert!(!rt.state.device.block_external_images);
        let index = rt
            .state
            .settings()
            .iter()
            .position(|(_, cmd, ..)| matches!(cmd, commands::Command::Set("empty")))
            .unwrap();
        click(&mut rt, &format!("setting-{index}"));
        rt.frame(0.);
        assert!(rt.state.mail.hide_empty);
        assert!(rt.find("settings-sidebar").is_some());
        click(&mut rt, "setting-0");
        assert_immediate(&rt, "dialog-Accounts");
        press(&mut rt, Key::Escape);
        assert!(rt.find("settings-sidebar").is_some());
        click(&mut rt, "settings-close");
        assert!(rt.find("settings-sidebar").is_none());
        assert!(rt.find("row-0").is_some());
    }
}
#[test]
fn cancelled_google_consent_clears_the_pending_code() {
    let mut rt = runtime((390., 844.));
    rt.state.device.proof = "test".into();
    rt.state.resume_sign_in(Some(String::new()));
    assert!(rt.state.device.proof.is_empty());
    assert!(rt.state.sample());
    rt.state.device.proof = "another-test".into();
    rt.state.resume_sign_in(None);
    assert!(rt.state.device.proof.is_empty());
    assert!(rt.state.panel == state::Panel::None);
}

#[cfg(target_arch = "wasm32")]
#[test]
fn google_sign_in_redirects_without_a_code_prompt() {
    let mut s = State::demo();
    s.show(Panel::Accounts);
    let mut navigated = false;
    s.redirect_to_google("proof".into(), || {
        navigated = true;
        true
    });
    assert!(navigated);
    assert!(s.panel == Panel::Accounts);
    assert_eq!(s.device.proof, "proof");
    s.resume_sign_in(None);
    assert!(s.device.proof.is_empty());
    s.redirect_to_google("other".into(), || false);
    assert!(s.panel == Panel::Accounts);
    assert!(s.device.proof.is_empty());
}

#[test]
fn calendar_popover_tracks_the_event_and_updates_rsvp() {
    let mut rt = runtime((1440., 900.));
    type_text(&mut rt, "gc");
    rt.frame(0.);
    assert!(rt.find("time-zone").is_some());
    assert!(rt.find("current-time").is_some());
    click(&mut rt, "event-0");
    let anchor = rt.find_by_role("button", "Design review").unwrap().rect;
    let popover = rt.find_by_role("region", "Design review").unwrap().rect;
    assert!(popover[0] >= anchor[0] + anchor[2] || popover[0] + popover[2] <= anchor[0]);
    assert!(rt.find("dialog-Event").is_none());
    assert!(rt.find("join-meeting").is_some());
    click(&mut rt, "rsvp-tentative");
    assert_eq!(
        rt.state.mail.events[0].invitation().unwrap().response,
        "tentative"
    );
    click(&mut rt, "event-6");
    assert_eq!(rt.state.event, 6);
    press(&mut rt, Key::Escape);
    assert!(rt.find("event-popover").is_none());
}

#[test]
fn calendar_opens_an_all_day_event() {
    let mut rt = runtime((1440., 900.));
    type_text(&mut rt, "gc");
    let start = rt.state.week_start();
    let event = &mut rt.state.mail.events[0];
    event.all_day = true;
    event.description = "Meeting notes and agenda.\n".repeat(120);
    event.start = start;
    event.end = start + 2 * 86_400;
    rt.frame(0.);
    click(&mut rt, "all-day-0-1");
    assert!(rt.state.panel == state::Panel::Event);
    assert_eq!(rt.state.event, 0);
    let footer = rt.find_by_role("button", "Yes").unwrap().rect;
    assert!(footer[1] + footer[3] <= 900.);
    type_text(&mut rt, "=");
    assert_eq!(rt.state.week, 1);
    assert!(rt.find("event-popover").is_none());
}

#[test]
fn inbox_hover_keeps_contact_visible_without_opening_mail() {
    let mut rt = runtime((1440., 900.));
    let initial = rt.state.current().unwrap().id.clone();
    for i in [1, 2] {
        let row = rt
            .elements()
            .into_iter()
            .find(|e| e.key.as_deref() == Some(&format!("row-{i}")))
            .unwrap()
            .rect;
        rt.pointer_move(row[0] + 120., row[1] + 15.);
        rt.frame(1. / 60.);
        let id = &rt.state.mail.threads[rt.state.rows()[i]].id;
        assert_eq!(rt.state.sidebar_thread.as_ref(), Some(id));
        assert_eq!(rt.state.current().unwrap().id, initial);
        assert!(rt.find("contact-email").is_some());
        assert!(rt.find("contact-domain").is_some());
        assert!(rt.find(&format!("related-{id}")).is_some());
    }
    rt.pointer_move(1250., 350.);
    rt.frame(1. / 60.);
    assert!(rt.find("contact-email").is_some());
    click(&mut rt, "recent-opens");
    assert!(rt.find("hide-side").is_some());
    assert_eq!(rt.state.screen, Screen::List);
}

#[test]
fn replies_and_sent_mail_retain_the_contacts_name() {
    let mut rt = runtime((1440., 900.));
    press(&mut rt, Key::Enter);
    let expected = ui::contact(&rt.state);
    assert_eq!(expected.0, "Alex Morgan");
    type_text(&mut rt, "r");
    assert_eq!(ui::contact(&rt.state), expected);
    press(&mut rt, Key::Escape);
    let id = rt.state.current().unwrap().id.clone();
    let t = rt
        .state
        .mail
        .threads
        .iter_mut()
        .find(|t| t.id == id)
        .unwrap();
    let sent = Letter {
        sent: true,
        from: demo::ME.into(),
        to: expected.1.to_uppercase(),
        ..Default::default()
    };
    assert!(sent.involves(&expected.1));
    assert!(!sent.involves("morgan@example.org"));
    rt.state.message = t.messages.len();
    t.messages.push(sent);
    assert_eq!(ui::contact(&rt.state), expected);
}

#[test]
fn message_headers_show_people_and_expand_independently() {
    for width in [1440., 390., 320.] {
        let mut rt = runtime((width, 900.));
        let prior = &mut rt.state.mail.threads[6].messages[0];
        prior.from = format!("Studio North <{}>", demo::ME);
        prior.to = "\"Allen, Daniel\" <daniel@example.org>".into();
        prior.cc = "Kullen Pak <kullen@example.org>, DANIEL@example.org".into();
        prior.bcc = "private@example.org".into();
        prior.reply_to = "replies@example.org".into();
        rt.state.open(6);
        rt.invalidate();
        rt.frame(0.);
        let has = |rt: &Runtime<State>, value: &str| {
            rt.elements()
                .iter()
                .any(|e| e.text.as_deref() == Some(value))
        };
        assert!(has(&rt, "Alex Morgan to Me"));
        click(&mut rt, "message-0");
        assert!(has(&rt, "Me to Daniel & Kullen"));
        assert!(!has(&rt, "private@example.org"));
        let opacity = |rt: &Runtime<State>| {
            rt.elements()
                .iter()
                .find(|e| e.key.as_deref() == Some("header-carets-0"))
                .unwrap()
                .opacity
        };
        rt.pointer_move(1., 1.);
        rt.frame(1. / 60.);
        assert_eq!(opacity(&rt), if width < 680. { 1. } else { 0. });
        let (x, y) = rt.find("message-0").unwrap();
        rt.pointer_move(x, y);
        rt.frame(1. / 60.);
        assert_eq!(opacity(&rt), 1.);
        click(&mut rt, "header-carets-0");
        assert_immediate(&rt, "header-details-0");
        assert_eq!(rt.state.message, 0);
        assert!(rt.find("header-details-1").is_none());
        assert!(has(&rt, "Studio North <sam@studio.example>"));
        assert!(has(&rt, "Allen, Daniel <daniel@example.org>"));
        assert!(has(
            &rt,
            "Kullen Pak <kullen@example.org>, DANIEL@example.org"
        ));
        assert!(has(&rt, "private@example.org"));
        assert!(has(&rt, "replies@example.org"));
        assert!(rt.elements().iter().any(|e| {
            e.text.as_ref().is_some_and(|t| {
                t.contains(" at\u{a0}") && (t.contains("PM\u{a0}") || t.contains("AM\u{a0}"))
            })
        }));
        click(&mut rt, "message-1");
        assert!(rt.find("header-details-1").is_some());
        assert!(rt.find("header-details-0").is_some());
        chord(&mut rt, Key::Text("H".into()), false, true);
        assert!(rt.find("header-details-1").is_none());
        assert!(rt.find("header-details-0").is_some());
        click(&mut rt, "header-carets-0");
        assert!(rt.find("header-details-0").is_none());
        assert!(rt.state.expanded.contains(&0));
        click(&mut rt, "collapse-message-0");
        assert!(!rt.state.expanded.contains(&0));
        chord(&mut rt, Key::Text("H".into()), false, true);
        assert!(rt.find("header-details-0").is_some());
        rt.state.open(0);
        rt.invalidate();
        rt.frame(0.);
        assert!(rt.find("header-details-0").is_none());
    }
}

#[test]
fn message_header_actions_use_the_clicked_letter() {
    for kind in ["reply", "all", "forward"] {
        let mut rt = runtime((1440., 900.));
        let m = &mut rt.state.mail.threads[6].messages[0];
        m.sent = false;
        m.from = "Eli Brooks <eli@example.org>".into();
        m.to = demo::ME.into();
        m.cc = "Jo <jo@example.org>".into();
        m.reference = "<first@example.org>".into();
        m.body = "The first message.".into();
        rt.state.open(6);
        rt.invalidate();
        rt.frame(0.);
        click(&mut rt, "message-0");
        let (x, y) = rt.find("message-0").unwrap();
        rt.pointer_move(x, y);
        rt.frame(1. / 60.);
        click(&mut rt, &format!("message-0-{kind}"));
        assert_eq!(rt.state.screen, Screen::Compose);
        let editor = &rt.state.editor;
        if kind == "forward" {
            assert!(editor.body.text.contains("The first message."));
            assert!(editor.to.text.is_empty());
        } else {
            assert_eq!(editor.source.reply, "<first@example.org>");
            assert_eq!(editor.to.text, "eli@example.org");
            assert_eq!(
                editor.cc.text,
                if kind == "all" { "jo@example.org" } else { "" }
            );
        }
    }
}

#[test]
fn keyboard_triage_and_reply() {
    let mut rt = runtime((1440., 900.));
    assert!(rt.find("hints").is_none());
    let [_, y, _, height] = rt
        .elements()
        .into_iter()
        .find(|e| e.key.as_deref() == Some("surface-List"))
        .unwrap()
        .rect;
    assert_eq!(y + height, 900.);
    type_text(&mut rt, "j");
    assert_eq!(rt.state.cursor, 1);
    type_text(&mut rt, "e");
    assert_eq!(rt.state.rows().len(), 23);
    type_text(&mut rt, "z");
    assert_eq!(rt.state.rows().len(), 24);
    press(&mut rt, Key::Enter);
    assert_eq!(rt.state.screen, Screen::Reader);
    press(&mut rt, Key::Enter);
    assert_eq!(rt.state.screen, Screen::Compose);
    type_text(&mut rt, "Hello Jane");
    assert_eq!(rt.state.editor.body.text, "Hello Jane");
    press(&mut rt, Key::Enter);
    type_text(&mut rt, "Second line");
    assert_eq!(rt.state.editor.body.text, "Hello Jane\nSecond line");
    rt.key(KeyEvent {
        key: Key::Enter,
        mods: Mods {
            cmd: true,
            ..Mods::NONE
        },
    });
    rt.frame(1. / 60.);
    assert_eq!(rt.state.screen, Screen::List);
    assert_eq!(rt.state.mail.threads[1].messages.len(), 2);
    assert!(rt.state.mail.queue.is_empty());
}

#[test]
fn system_theme_tracks_live_changes_and_respects_overrides() {
    use rune::ColorScheme::{Dark, Light, System};
    let mut rt = runtime((1280., 760.));
    let colors = |rt: &Runtime<State>| {
        let elements = rt.elements();
        let fill = |key| {
            elements
                .iter()
                .find(|e| e.key.as_deref() == Some(key))
                .unwrap()
                .fill
        };
        let ink = elements
            .iter()
            .find(|e| e.text.as_deref() == Some("Important"))
            .unwrap()
            .text_color
            .unwrap();
        assert_eq!(fill("workspace"), fill("context"));
        assert_ne!(fill("workspace"), fill("row-0"));
        (fill("workspace"), ink)
    };
    let paper = rune::Color::srgb(0xf5f5f5);
    let ink = rune::Color::srgb(0x101010);
    let light = (paper, ink);
    let dark = (ink, paper);
    assert_eq!(rt.state.device.theme, System);
    assert_eq!(colors(&rt), light);
    rt.set_system_dark(true);
    rt.frame(0.);
    assert_eq!(colors(&rt), dark);
    for (theme, expected) in [(Light, light), (Dark, dark), (System, light)] {
        chord(&mut rt, Key::Command('l'), true, true);
        assert_eq!(rt.state.device.theme, theme);
        if theme == Dark {
            rt.set_system_dark(false);
            rt.frame(0.);
        }
        assert_eq!(colors(&rt), expected);
        let saved = serde_json::to_string(&rt.state.device).unwrap();
        assert_eq!(
            serde_json::from_str::<cache::Device>(&saved).unwrap().theme,
            theme
        );
    }
}

#[test]
fn search_covers_mail_and_reuses_suggestions() {
    for width in [390., 900., 1440.] {
        let mut rt = runtime((width, 844.));
        rt.set_system_dark(width == 900.);
        type_text(&mut rt, "/");
        assert_immediate(&rt, "search-surface");
        assert!(rt.find("overlay").is_none());
        let rect = rt.find_by_role("search", "Search mail").unwrap().rect;
        assert_eq!(rect[0], 0.);
        let right = rt
            .elements()
            .iter()
            .find(|e| e.key.as_deref() == Some("context"))
            .map_or(width, |e| e.rect[0] - 1.);
        assert!((rect[0] + rect[2] - right).abs() < 0.1);
        assert_eq!(rect[1] + rect[3], 844.);
        assert!(
            rt.elements()
                .iter()
                .any(|e| e.focused && e.key.as_deref() == Some("search-field"))
        );
        click(&mut rt, "search-close");
        assert_immediate(&rt, "row-0");
        type_text(&mut rt, "/");
        let email = rt.state.suggestions()[0].1.to_owned();
        assert!(email.contains('@'));
        click(&mut rt, "suggestion-1");
        assert!(rt.state.query.contains(&email));
        press(&mut rt, Key::Escape);
        type_text(&mut rt, "/from:");
        assert_eq!(rt.state.suggestions().len(), 1);
        press(&mut rt, Key::Down);
        press(&mut rt, Key::Enter);
        assert!(rt.state.query.contains(&email));
        assert_eq!(rt.state.mail.recent_searches.len(), 1);
    }
}

#[test]
fn pointer_commands_and_search() {
    let mut rt = runtime((1280., 760.));
    choose_from_drawer(&mut rt, "Commands");
    assert_eq!(rt.state.panel, Panel::Commands);
    type_text(&mut rt, "star or");
    assert_eq!(rt.state.input.text, "star or");
    press(&mut rt, Key::Enter);
    assert!(rt.state.current().unwrap().has("STARRED"));
    click(&mut rt, "search");
    type_text(&mut rt, "from:ken");
    press(&mut rt, Key::Enter);
    assert_eq!(rt.state.folder, Folder::Search);
    assert!(rt.state.rows().is_empty());
    press(&mut rt, Key::Escape);
    type_text(&mut rt, "gs");
    assert_eq!(rt.state.folder, Folder::Starred);
    assert!(rt.state.rows().len() >= 2);
}

#[test]
fn phone_touch_composition_and_reminders() {
    let mut rt = runtime((390., 844.));
    assert!(rt.find("context").is_none());
    click(&mut rt, "select-0");
    click(&mut rt, "row-2");
    assert_eq!(rt.state.selected, ["0".into(), "2".into()].into());
    click(&mut rt, "clear");
    click(&mut rt, "row-0");
    assert_eq!(rt.state.screen, Screen::Reader);
    click(&mut rt, "bottom-Remind");
    assert_eq!(rt.state.panel, Panel::Remind);
    click(&mut rt, "choice-0");
    assert_eq!(rt.state.mail.features.jobs.len(), 1);
    assert_eq!(rt.state.rows().len(), 23);
    click(&mut rt, "bottom-Compose");
    assert_eq!(rt.state.screen, Screen::Compose);
    type_text(&mut rt, "name@example.org");
    assert_eq!(rt.state.editor.to.text, "name@example.org");
    click(&mut rt, "subject");
    type_text(&mut rt, "Hello");
    click(&mut rt, "body");
    type_text(&mut rt, "From the phone");
    click(&mut rt, "bottom-Draft");
    assert!(rt.state.mail.threads[0].last().draft);
    assert_eq!(rt.state.mail.threads[0].last().body, "From the phone");
}

#[test]
fn bulk_undo_and_offline_rejection() {
    let mut s = State::demo();
    s.select(0, false);
    s.select(1, false);
    s.act(Action::Done);
    assert_eq!(s.rows().len(), 22);
    s.undo();
    assert_eq!(s.rows().len(), 24);
    s.cursor = 0;
    s.device.session = "local".into();
    s.act(Action::Star);
    s.act(Action::Read);
    let mut restored = s.mail;
    assert_eq!(restored.queue.len(), 2);
    let first = restored.queue.pop_front().unwrap();
    restored.rollback(first.op);
    assert!(!restored.threads[0].has("STARRED"));
    assert!(!restored.threads[0].has("UNREAD"));
    let original = demo::mailbox().threads[0].clone();
    restored.merge(vec![original], &[]);
    assert!(!restored.threads[0].has("UNREAD"));
    restored.merge(vec![], &["0".into()]);
    assert!(restored.threads.iter().all(|t| t.id != "0"));
}

#[test]
fn long_meeting_links_and_quoted_text_wrap_inside_the_message() {
    for width in [1440., 390., 320.] {
        let mut rt = runtime((width, 900.));
        demo::meeting(&mut rt.state);
        rt.invalidate();
        rt.frame(0.);
        let m = rt.state.current().unwrap().last();
        let elements = rt.elements();
        let card = elements
            .iter()
            .find(|e| e.key.as_deref() == Some("letter-0"))
            .unwrap()
            .rect;
        for value in m.body.split("\n\n").map(|t| t.trim_start_matches(">> ")) {
            let element = elements
                .iter()
                .find(|e| e.text.as_deref() == Some(value))
                .expect("Keep the original text intact");
            let [w, h] = element.text_size.unwrap();
            assert!(
                w <= element.rect[2] + 1.,
                "{width}: {w} exceeds {} for {value}",
                element.rect[2]
            );
            assert!(element.rect[0] + w <= card[0] + card[2]);
            assert!(
                element.wrap
                    && !element.text_cut
                    && h > element.text_style.as_ref().unwrap().line_height
            );
        }
        // Click the last visual line of the link. The headless host records the request.
        let url = mime::links(&m.body).next().unwrap().to_owned();
        let [x, y, _, height] = rt.find_by_role("link", &url).unwrap().rect;
        rt.pointer_down(x + 3., y + height - 10.);
        rt.pointer_up(x + 3., y + height - 10.);
        rt.frame(1. / 60.);
        assert_eq!(rt.take_url_requests(), [url]);
        assert!(rt.find("message-links-0").is_some());
    }
}

#[test]
fn inline_mail_indents_nested_replies_and_opens_images() {
    let mut rt = runtime((390., 844.));
    demo::inline(&mut rt.state);
    rt.invalidate();
    rt.frame(0.);
    assert!(!rt.elements().iter().any(|e| {
        e.text
            .as_deref()
            .is_some_and(|text| text.contains("Thanks for sharing"))
    }));
    click(&mut rt, "quoted-text-0");
    let elements = rt.elements();
    let left = |prefix: &str| {
        elements
            .iter()
            .find(|e| e.text.as_deref().is_some_and(|v| v.starts_with(prefix)))
            .unwrap()
            .rect[0]
    };
    assert!(left("Can you send") > left("Thanks for sharing"));
    assert!(left("Thanks for sharing") > left("Here is"));
    assert!(rt.find("file-message-0-0").is_none());
    click(&mut rt, "inline-0-1");
    assert_eq!(rt.state.panel, Panel::Attachment);
}

#[test]
fn message_round_trip() {
    let mut t = demo::mailbox().threads[0].clone();
    let m = &mut t.messages[0];
    m.cc = "Sam <alias@test.org>, Another <another@test.org>".into();
    m.to = "sam@test.org, work@test.org".into();
    m.reply_to = "Alex <reply@test.org>".into();
    let mut d = mime::reply(
        &t.id,
        t.last(),
        &["sam@test.org".into(), "alias@test.org".into()],
        true,
        false,
    );
    assert_eq!(d.to, "reply@test.org, work@test.org");
    assert_eq!(d.cc, "another@test.org");
    d.subject = "Résumé — review".into();
    d.body = "Hello <Sam> https://example.org".into();
    d.files.push(File {
        name: "test.txt".into(),
        data: B64.encode("content").into(),
        mime: "text/plain".into(),
        ..File::default()
    });
    let raw = mime::encode(
        &d,
        "message@test.org",
        &[(
            "https://example.org".into(),
            "https://track.test/click".into(),
        )]
        .into(),
        Some("https://track.test/open"),
    )
    .unwrap();
    let data = B64.decode(raw).unwrap();
    let msg = mail_parser::MessageParser::default()
        .parse(data.as_slice())
        .unwrap();
    assert_eq!(msg.subject(), Some(d.subject.as_str()));
    assert_eq!(msg.message_id(), Some("message@test.org"));
    assert!(msg.body_html(0).unwrap().contains("&lt;Sam&gt;"));
    assert!(
        msg.body_html(0)
            .unwrap()
            .contains("https://track.test/open")
    );
    assert!(
        msg.body_html(0)
            .unwrap()
            .contains("https://track.test/click")
    );
    assert_eq!(msg.attachments().count(), 1);
    d.to = "one@test.org\r\nBcc: other@test.org".into();
    assert!(!mime::valid(&d, false));
}

#[test]
fn schedule_input_is_bounded() {
    for v in ["30m", "2h", "1d", "tomorrow", "next week"] {
        assert!(when(v).unwrap() > now())
    }
    for v in ["0m", "-1d", "100000000000000d", "x", ""] {
        assert!(when(v).is_none())
    }
}

#[test]
fn hovering_an_attachment_offers_a_direct_download() {
    let mut rt = runtime((1440., 900.));
    click(&mut rt, "row-3");
    for draft in [false, true] {
        if draft {
            type_text(&mut rt, "f");
        }
        let tile = rt.find_by_role("button", "Iridium.svg").unwrap();
        let download =
            |rt: &Runtime<State>| rt.find_by_role("button", "Download Iridium.svg").unwrap();
        assert_eq!(download(&rt).opacity, 0.);
        rt.pointer_move(tile.rect[0] + 20., tile.rect[1] + 20.);
        rt.frame(1. / 60.);
        let button = download(&rt);
        assert_eq!(button.opacity, 1.);
        assert_eq!(button.rect[0] + button.rect[2], tile.rect[0] + tile.rect[2]);
        assert_eq!(button.rect[1] + button.rect[3], tile.rect[1] + tile.rect[3]);
        click(&mut rt, button.key.as_deref().unwrap());
        assert_eq!(
            rt.file_dialog().unwrap().1.file_name.as_deref(),
            Some("Iridium.svg")
        );
        assert_eq!(rt.state.panel, Panel::None);
        rt.resolve_file_dialog_handle(None).unwrap();
        rt.pointer_move(1., 1.);
        rt.frame(1. / 60.);
        assert_eq!(download(&rt).opacity, 0.);
    }
    assert_eq!(rt.state.editor.source.files.len(), 3);
}

#[test]
fn conversation_attachments_wrap_and_open_without_a_transition() {
    for width in [1440., 390., 320.] {
        let mut rt = runtime((width, 844.));
        rt.state.images = Some(std::sync::Arc::new(rune::ImageCache::new(
            std::sync::Arc::new(|| {}),
        )));
        assert!(rt.find("paperclip-3").is_some());
        click(&mut rt, "row-3");
        let image = rt.find_by_role("button", "Iridium.svg").unwrap();
        let csv = rt.find_by_role("button", &demo::guest_list().name).unwrap();
        let copy = rt.find_by_role("button", "campaign.txt").unwrap();
        assert_eq!(image.rect[2..], [154., 103.]);
        assert_eq!(csv.rect[2..], image.rect[2..]);
        assert_eq!(copy.rect[2..], image.rect[2..]);
        assert_eq!(image.rect[1] == csv.rect[1], width >= 390.);
        assert_eq!(image.rect[1] == copy.rect[1], width >= 680.);
        for tile in [image, csv, copy] {
            assert!(tile.rect[0] >= 0. && tile.rect[0] + tile.rect[2] <= width);
        }
        assert!(rt.find("remove-file-0").is_none());
        click(&mut rt, "file-message-0-0");
        assert_eq!(rt.state.panel, Panel::Attachment);
        assert_immediate(&rt, "preview-download");
        assert_eq!(rt.state.preview.as_ref().unwrap().name, "Iridium.svg");
        press(&mut rt, Key::Escape);
        assert_immediate(&rt, "file-message-0-0");
        assert!(rt.state.preview.is_none());

        rt.key(KeyEvent {
            key: Key::Text("o".into()),
            mods: Mods {
                cmd: true,
                ..Mods::NONE
            },
        });
        rt.frame(0.);
        assert_immediate(&rt, "dialog-Resources");
        click(&mut rt, "choice-0");
        assert_immediate(&rt, "dialog-Attachment");
        click(&mut rt, "preview-close");
        assert_eq!(rt.state.screen, Screen::Reader);
        assert_eq!(rt.state.panel, Panel::None);
    }
}

#[cfg(not(target_arch = "wasm32"))]
#[test]
fn dropping_files_into_a_draft_preserves_order_and_the_message() {
    let mut rt = runtime((1440., 900.));
    type_text(&mut rt, "c");
    click(&mut rt, "body");
    type_text(&mut rt, "Please review both files.");
    let target = rt.find("body");
    assert!(target.is_some());
    rt.drag_file_handles(target);
    rt.frame(1. / 60.);
    assert!(rt.state.editor.dragging_files);
    rt.drop_file_handles(
        vec![
            rune::FileHandle::from_bytes("Mark.svg", include_bytes!("../web/mark.svg").to_vec())
                .with_mime("application/octet-stream"),
            rune::FileHandle::from_bytes("Guests.csv", b"Name,RSVP".to_vec()),
        ],
        target,
    );
    rt.frame(1. / 60.);
    let start = std::time::Instant::now();
    while rt.state.editor.pending_files > 0 {
        assert!(start.elapsed().as_secs() < 5);
        rt.frame(1. / 60.);
        std::thread::yield_now();
    }
    rt.frame(1. / 60.);
    assert!(!rt.state.editor.dragging_files);
    assert_eq!(rt.state.editor.body.text, "Please review both files.");
    let files = &rt.state.editor.source.files;
    assert_eq!(files.len(), 2);
    assert_eq!(files[0].mime, "image/svg+xml");
    assert_eq!(files[1].mime, "text/csv");
    assert!(rt.find("file-draft-1").is_some());
}

#[test]
fn draft_attachment_preview_and_remove_are_independent() {
    for width in [1440., 390.] {
        let mut rt = runtime((width, 844.));
        rt.state.images = Some(std::sync::Arc::new(rune::ImageCache::new(
            std::sync::Arc::new(|| {}),
        )));
        click(&mut rt, "row-3");
        type_text(&mut rt, "f");
        let files = &rt.state.editor.source.files;
        assert_eq!(files.len(), 3);
        let subject = rt.state.editor.subject.text.clone();
        let body = rt.state.editor.body.text.clone();
        let image = rt.find_by_role("button", "Iridium.svg").unwrap();
        let remove = rt.find_by_role("button", "Remove Iridium.svg").unwrap();
        if width < 680. {
            assert_eq!(remove.opacity, 1.);
            assert_eq!(remove.rect[2..], [44., 44.]);
        } else {
            assert_eq!(remove.opacity, 0.);
            rt.pointer_move(image.rect[0] + 20., image.rect[1] + 20.);
            rt.frame(1. / 60.);
            assert_eq!(
                rt.find_by_role("button", "Remove Iridium.svg")
                    .unwrap()
                    .opacity,
                1.
            );
        }
        click(&mut rt, "file-draft-0");
        assert_eq!(rt.state.panel, Panel::Attachment);
        assert!(rt.find("preview-image").is_some());
        press(&mut rt, Key::Escape);
        assert_eq!(rt.state.screen, Screen::Compose);
        assert_eq!(rt.state.editor.source.files.len(), 3);
        assert_eq!(rt.state.editor.subject.text, subject);
        assert_eq!(rt.state.editor.body.text, body);
        let (x, y) = rt.find("file-draft-1").unwrap();
        rt.pointer_move(x, y);
        rt.frame(1. / 60.);
        click(&mut rt, "remove-file-1");
        let files = &rt.state.editor.source.files;
        assert_eq!(files.len(), 2);
        assert_eq!(files[0].name, "Iridium.svg");
        assert_eq!(files[1].name, "campaign.txt");
        assert_eq!(rt.state.current().unwrap().last().files.len(), 3);
        assert_eq!(rt.state.panel, Panel::None);
    }
}

#[test]
fn paperclip_includes_earlier_letters_and_filenames_keep_their_type() {
    let mut rt = runtime((390., 844.));
    rt.state.mail.threads[6].messages[0].files = vec![
        File {
            name: "roadmap.v2.pdf".into(),
            mime: "application/pdf".into(),
            ..File::default()
        },
        File {
            name: "attachment".into(),
            mime: "image/png".into(),
            ..File::default()
        },
        File {
            name: ".env".into(),
            ..File::default()
        },
    ];
    rt.invalidate();
    rt.frame(1. / 60.);
    assert!(rt.find("paperclip-6").is_some());
    click(&mut rt, "row-6");
    click(&mut rt, "message-0");
    let elements = rt.elements();
    for label in ["roadmap.v2", "PDF", "attachment", "PNG", ".env", "FILE"] {
        assert!(
            elements.iter().any(|e| e.text.as_deref() == Some(label)),
            "Missing {label}"
        );
    }
}

#[test]
fn mobile_keyboard_paste_and_modal_dismissal() {
    let mut rt = runtime((390., 844.));
    click(&mut rt, "bottom-Compose");
    rt.set_keyboard_inset(320.);
    rt.frame(1. / 60.);
    let (_, y) = rt.find("bottom-Send").unwrap();
    assert!(y < 524., "The keyboard covers Send at {y}");
    click(&mut rt, "body");
    rt.paste("data:image/png;base64,YWJj");
    rt.frame(1. / 60.);
    assert_eq!(rt.state.editor.source.files.len(), 1);
    assert!(rt.state.editor.body.text.is_empty());
    rt.paste("Text");
    rt.frame(1. / 60.);
    assert_eq!(rt.state.editor.body.text, "Text");
    click(&mut rt, "bottom-Send later");
    assert_eq!(rt.state.panel, Panel::Schedule);
    assert_immediate(&rt, "dialog-Schedule");
    click(&mut rt, "close");
    assert_eq!(rt.state.screen, Screen::Compose);
    assert_eq!(rt.state.panel, Panel::None);
    assert_immediate(&rt, "body");
}

#[test]
fn drafts_reopen_without_duplicates() {
    let mut rt = runtime((1280., 800.));
    type_text(&mut rt, "gd");
    assert_eq!(rt.state.rows().len(), 1);
    press(&mut rt, Key::Enter);
    assert_eq!(rt.state.screen, Screen::Compose);
    assert!(!rt.state.editor.body.text.is_empty());
    type_text(&mut rt, " revised");
    click(&mut rt, "save");
    assert_eq!(rt.state.rows().len(), 1);
    let t = rt.state.current().unwrap();
    assert_eq!(t.messages.len(), 1);
    assert!(t.last().body.ends_with(" revised"));
}

#[test]
fn labels_snippets_and_schedule() {
    let mut rt = runtime((1024., 760.));
    type_text(&mut rt, "l");
    type_text(&mut rt, "Review");
    press(&mut rt, Key::Enter);
    assert!(rt.state.current().unwrap().has("Review"));
    type_text(&mut rt, "y");
    assert!(!rt.state.current().unwrap().has("Review"));
    type_text(&mut rt, "r");
    click(&mut rt, "insert");
    click(&mut rt, "choice-0");
    assert!(rt.state.editor.body.text.contains("Thanks"));
    click(&mut rt, "schedule");
    type_text(&mut rt, "2h");
    press(&mut rt, Key::Enter);
    assert_eq!(rt.state.mail.features.jobs[0].kind, "send");
    assert!(rt.state.mail.queue.is_empty());
}

#[test]
fn phone_inline_reply_stays_above_keyboard() {
    let mut rt = runtime((390., 844.));
    click(&mut rt, "row-0");
    click(&mut rt, "bottom-Reply");
    assert_eq!(rt.state.screen, Screen::Compose);
    rt.set_keyboard_inset(335.);
    for _ in 0..30 {
        rt.frame(1. / 60.);
    }
    let (_, y) = rt.find("body").unwrap();
    assert!((0.0..454.0).contains(&y), "The reply is at y = {y}.");
    type_text(&mut rt, "I can meet on Friday.");
    assert_eq!(rt.state.editor.body.text, "I can meet on Friday.");
    click(&mut rt, "bottom-Send");
    assert_eq!(rt.state.screen, Screen::List);
}

#[test]
fn selected_rows_join_until_a_gap_or_date_heading() {
    for size in [(1440., 900.), (390., 844.)] {
        let mut rt = runtime(size);
        let top_radii = |rt: &Runtime<State>| {
            let elements = rt.elements();
            (0..8)
                .map(|i| {
                    let key = format!("row-{i}");
                    elements
                        .iter()
                        .find(|e| e.key.as_deref() == Some(&key))
                        .unwrap()
                        .radius
                })
                .collect::<Vec<_>>()
        };
        click(&mut rt, "select-0");
        shift_click(&mut rt, "select-7");
        // The demo inserts a date heading before row six.
        assert_eq!(top_radii(&rt), [4., 0., 0., 0., 0., 0., 4., 0.]);
        click(&mut rt, "select-1");
        assert_eq!(top_radii(&rt), [4., 4., 4., 0., 0., 0., 4., 0.]);
        click(&mut rt, "clear");
        assert_eq!(top_radii(&rt), [4.; 8]);
    }
}

#[test]
fn shift_click_selects_an_inclusive_range_from_either_direction() {
    let mut rt = runtime((1440., 900.));
    let n = rt.state.rows().len();
    let star_opacity = |rt: &Runtime<State>| {
        rt.elements()
            .iter()
            .find(|e| e.key.as_deref() == Some("status-2"))
            .unwrap()
            .opacity
    };
    assert_eq!(star_opacity(&rt), 1.);
    let (x, y) = rt.find("row-2").unwrap();
    rt.pointer_move(x, y);
    rt.frame(1. / 60.);
    assert_eq!(star_opacity(&rt), 1.);
    let (x, y) = rt.find("select-2").unwrap();
    rt.pointer_move(x, y);
    rt.frame(1. / 60.);
    assert_eq!(star_opacity(&rt), 0.);
    click(&mut rt, "select-2");
    assert_eq!(rt.state.selected, ["2".into()].into());
    shift_click(&mut rt, "select-7");
    assert_eq!(rt.state.selected, (2..=7).map(|i| i.to_string()).collect());
    assert_eq!(rt.state.screen, Screen::List);
    assert_eq!(rt.state.rows().len(), n);
    shift_click(&mut rt, "row-4");
    assert_eq!(rt.state.selected, (2..=4).map(|i| i.to_string()).collect());
    click(&mut rt, "clear");
    click(&mut rt, "select-7");
    shift_click(&mut rt, "row-1");
    assert_eq!(rt.state.selected, (1..=7).map(|i| i.to_string()).collect());
    press(&mut rt, Key::Escape);
    shift_click(&mut rt, "select-3");
    assert_eq!(rt.state.selected, ["3".into()].into());
    click(&mut rt, "select-3");
    assert!(rt.state.selected.is_empty());
    click(&mut rt, "row-1");
    assert_eq!(rt.state.screen, Screen::Reader);
}

#[test]
fn shift_click_uses_visible_order_and_preserves_individual_picks() {
    let mut s = State::demo();
    s.select(7, false);
    s.select(2, false);
    s.mail.threads.swap(0, 2);
    s.reconcile_selection();
    s.select(1, true);
    assert_eq!(s.selected, ["7".into(), "2".into(), "1".into()].into());
    s.toggle_filter(Filter::Starred);
    s.select(0, false);
    s.select(2, true);
    assert_eq!(s.selected, ["2".into(), "9".into(), "15".into()].into());
    s.mail.threads[0].labels.remove("STARRED");
    s.reconcile_selection();
    assert_eq!(s.selected, ["9".into(), "15".into()].into());
}

#[test]
fn shift_click_and_keyboard_use_the_same_anchor() {
    let mut rt = runtime((1280., 760.));
    type_text(&mut rt, "jx");
    shift_click(&mut rt, "row-3");
    chord(&mut rt, Key::Text("K".into()), false, true);
    assert_eq!(rt.state.selected, ["1".into(), "2".into()].into());
    chord(&mut rt, Key::Text("J".into()), false, true);
    assert_eq!(
        rt.state.selected,
        ["1".into(), "2".into(), "3".into()].into()
    );
    click(&mut rt, "bulk-Done");
    assert!(rt.state.selected.is_empty());
    for (i, t) in rt.state.mail.threads.iter().enumerate().take(5) {
        assert_eq!(t.has("INBOX"), !(1..=3).contains(&i));
    }
}

#[test]
fn long_mailbox_mounts_only_visible_rows_and_follows_keyboard() {
    let mut rt = runtime((1280., 760.));
    let base = rt.state.mail.threads[0].clone();
    rt.state.mail.threads = (0..1200)
        .map(|i| Thread {
            id: format!("large-{i}"),
            ..base.clone()
        })
        .collect();
    rt.frame(1. / 60.);
    assert!(rt.find("row-0").is_some());
    assert!(rt.find("row-950").is_none());
    click(&mut rt, "select-0");
    rt.state.cursor = 949;
    type_text(&mut rt, "j");
    for _ in 0..30 {
        rt.frame(1. / 60.);
    }
    let (_, y) = rt
        .find("row-950")
        .expect("The row should mount during keyboard navigation.");
    assert!((72.0..730.0).contains(&y), "The selected row is at {y}.");
    shift_click(&mut rt, "select-950");
    assert_eq!(rt.state.selected.len(), 951);
    assert!(rt.state.selected.contains("large-500"));
    press(&mut rt, Key::Escape);
    press(&mut rt, Key::Enter);
    assert_eq!(rt.state.active, "large-950");
}

#[test]
fn search_includes_older_mail_and_recent_opens_match_message_ids() {
    let mut s = State::demo();
    let t = &mut s.mail.threads[0];
    t.messages[0].body = "Will the printer deliver the exhibition catalogue?".into();
    t.messages[0].reference = "<test-id@iridium.local>".into();
    t.messages.push(Letter {
        from: "Sam <sam@studio.example>".into(),
        body: "Yes.".into(),
        sent: true,
        ..Letter::default()
    });
    let id = t.id.clone();
    s.search("from:alex catalogue".into());
    assert_eq!(s.rows().len(), 1);
    let mut hit = iridium_types::Hit {
        message: "test-id@iridium.local".into(),
        ..Default::default()
    };
    s.open_hit(&hit);
    assert_eq!(s.active, id);
    hit.message = "missing@iridium.local".into();
    s.open_hit(&hit);
    assert_eq!(s.folder, Folder::Search);
    assert_eq!(s.query, "rfc822msgid:missing@iridium.local");
}

#[test]
fn split_gallery_and_activation() {
    for width in [1440., 390.] {
        let mut rt = runtime((width, 900.));
        let gear = |rt: &Runtime<State>| {
            rt.find_by_role("button", "Split Inbox Settings")
                .unwrap()
                .opacity
        };
        assert!(rt.find("split").is_none());
        if width > 680. {
            assert_eq!(gear(&rt), 0.);
            let (x, y) = rt.find("header").unwrap();
            rt.pointer_move(x, y);
            rt.frame(1. / 60.);
            assert_eq!(gear(&rt), 1.);
            rt.pointer_move(x, 400.);
            rt.frame(1. / 60.);
            assert_eq!(gear(&rt), 0.);
            rt.pointer_move(x, y);
            rt.frame(1. / 60.);
        }
        assert_eq!(gear(&rt), 1.);
        click(&mut rt, "split-settings");
        assert_immediate(&rt, "dialog-SplitSettings");
        click(&mut rt, "hide-empty-splits");
        assert!(rt.state.mail.hide_empty);
        click(&mut rt, "hide-empty-splits");
        click(&mut rt, "add-split");
        assert_immediate(&rt, "dialog-Library");
        click(&mut rt, "category-2");
        assert_eq!(rt.state.split_category, 2);
        assert_eq!(rt.state.choices()[0].0, "GitHub");
        click(&mut rt, "library-search");
        type_text(&mut rt, "github");
        assert_eq!(rt.state.input.text, "github");
        assert_eq!(rt.state.choices().len(), 1);
        click(&mut rt, "choice-0");
        assert_immediate(&rt, "dialog-Split");
        assert!(rt.state.mail.splits.is_empty());
        click(&mut rt, "split-hide");
        click(&mut rt, "split-back");
        assert_eq!(rt.state.panel, Panel::Library);
        click(&mut rt, "choice-0");
        assert!(!rt.state.split_form.options.hide_empty);
        click(&mut rt, "split-save");
        assert_immediate(&rt, "dialog-SplitSettings");
        assert_eq!(rt.state.mail.splits, ["from:github.com"]);
        click(&mut rt, "split-toggle-0");
        assert!(rt.state.mail.splits.is_empty());
        click(&mut rt, "splits-Inactive");
        click(&mut rt, "split-toggle-0");
        assert!(rt.state.mail.inactive_splits.is_empty());
        click(&mut rt, "splits-Active");
        click(&mut rt, "split-open-0");
        assert_eq!(rt.state.query, "from:github.com");
    }
}
#[test]
fn saved_splits_and_bulk_reminders() {
    let mut rt = runtime((1440., 900.));
    let (x, y) = rt.find("header").unwrap();
    rt.pointer_move(x, y);
    rt.frame(0.);
    click(&mut rt, "split-settings");
    click(&mut rt, "add-split");
    click(&mut rt, "build-split");
    type_text(&mut rt, "Alex");
    click(&mut rt, "split-definition");
    type_text(&mut rt, "from:alex");
    click(&mut rt, "split-also");
    press(&mut rt, Key::Enter);
    assert_eq!(rt.state.mail.splits, ["from:alex"]);
    assert_eq!(rt.state.split_name("from:alex"), "Alex");
    press(&mut rt, Key::Escape);
    assert_eq!(rt.state.panel, Panel::None);
    click(&mut rt, "split-0");
    assert_eq!(rt.state.query, "from:alex");
    click(&mut rt, "remove-split");
    assert!(rt.state.mail.splits.is_empty());
    press(&mut rt, Key::Escape);
    type_text(&mut rt, "xjxh");
    click(&mut rt, "choice-1");
    assert_eq!(rt.state.mail.features.jobs.len(), 2);
    assert!(rt.state.selected.is_empty());
    type_text(&mut rt, "gh");
    assert_eq!(rt.state.rows().len(), 2);
    type_text(&mut rt, "h");
    click(&mut rt, "choice-0");
    assert_eq!(rt.state.mail.features.jobs.len(), 2);
}

#[test]
fn split_details_and_custom_labels() {
    for width in [390., 1440.] {
        let mut rt = runtime((width, 844.));
        rt.state.mail.rules.push(Rule {
            label: "Team Updates".into(),
            ..Default::default()
        });
        rt.state.show(Panel::Library);
        rt.invalidate();
        rt.frame(0.);
        click(&mut rt, "choice-1");
        assert!(rt.find("split-also").is_none());
        assert!(rt.find("split-off").is_some());
        click(&mut rt, "split-hide");
        click(&mut rt, "split-save");
        assert!(rt.state.mail.split_options[crate::splits::CALENDAR_QUERY].hide_empty);
        click(&mut rt, "split-calendar");
        click(&mut rt, "split-off");
        assert!(rt.state.mail.hide_calendar_split);
        click(&mut rt, "add-split");
        click(&mut rt, "build-split");
        assert_immediate(&rt, "dialog-Split");
        type_text(&mut rt, "Studio");
        click(&mut rt, "split-definition");
        type_text(&mut rt, "subject:\"survey results\"");
        click(&mut rt, "split-labels");
        click(&mut rt, "auto-label-0");
        click(&mut rt, "labels-done");
        click(&mut rt, "split-operator");
        click(&mut rt, "split-save");
        let q = &rt.state.mail.splits[0];
        assert_eq!(rt.state.split_name(q), "Studio");
        let mut t = rt.state.mail.threads[0].clone();
        t.messages.last_mut().unwrap().subject = "Team survey results".into();
        assert!(!t.matches_search(&q.to_lowercase()));
        t.labels.insert("Iridium/Team Updates".into());
        assert!(t.matches_search(&q.to_lowercase()));
        assert!(!t.matches_search("from:foo@invalid OR label:\"team updates\""));
        assert!(t.matches_search("from:foo@invalid OR label:\"iridium/team updates\""));
        assert!(!rt.state.mail.belongs(&t, Folder::Important));
        click(&mut rt, "split-edit-0");
        click(&mut rt, "split-also");
        click(&mut rt, "split-save");
        assert!(rt.state.mail.belongs(&t, Folder::Important));
    }
}
#[test]
fn independent_local_drafts_and_attachment_guard() {
    let mut rt = runtime((1280., 800.));
    type_text(&mut rt, "c");
    type_text(&mut rt, "sam@example.com");
    click(&mut rt, "body");
    type_text(&mut rt, "Keep this message");
    press(&mut rt, Key::Escape);
    type_text(&mut rt, "r");
    type_text(&mut rt, "And this reply");
    press(&mut rt, Key::Escape);
    type_text(&mut rt, "gd");
    assert_eq!(rt.state.mail.local_drafts.len(), 2);
    click(&mut rt, "local-drafts");
    click(&mut rt, "choice-1");
    assert_eq!(rt.state.editor.body.text, "Keep this message");
    rt.state.editor.pending_files = 1;
    click(&mut rt, "send");
    assert_eq!(rt.state.screen, Screen::Compose);
    assert!(rt.state.notice.contains("attachments"));
    rt.state.editor.pending_files = 0;
    click(&mut rt, "discard");
    assert_eq!(rt.state.mail.local_drafts.len(), 1);
    assert_eq!(rt.state.mail.local_drafts[0].body, "And this reply");
    click(&mut rt, "local-drafts");
    click(&mut rt, "choice-0");
    assert_eq!(rt.state.editor.body.text, "And this reply");
}
