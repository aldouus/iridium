//! Iridium mail.
#![forbid(unsafe_code)]
#[cfg(any(target_vendor = "apple", all(test, not(target_arch = "wasm32"))))]
pub mod access;
mod agenda;
mod cache;
mod commands;
mod demo;
mod favicons;
mod folders;
#[cfg(any(target_os = "ios", all(test, not(target_arch = "wasm32"))))]
pub mod ios;
mod mail;
mod mime;
mod navigation;
mod network;
#[cfg(not(target_arch = "wasm32"))]
pub mod oauth;
mod pdf;
mod recipients;
mod remote_images;
mod scheduled;
mod search;
mod session;
mod shortcuts;
mod splits;
mod state;
#[cfg(test)]
mod tests;
mod ui;

use rune::{App, AppSpec};
use state::{Panel, State};

const UI_FACE: &[u8] = include_bytes!("../fonts/pp-neue-corp/PPNeueCorp-NormalMedium.woff2");

// Rune keeps Inter on web. Native custom font lists replace its default faces.
#[cfg(not(target_arch = "wasm32"))]
static FONTS: std::sync::LazyLock<[&[u8]; 3]> = std::sync::LazyLock::new(|| {
    [
        UI_FACE,
        rune::text::fonts::default_fonts::native_inter_bytes(0).as_ref(),
        rune::text::fonts::default_fonts::native_inter_bytes(2).as_ref(),
    ]
});

fn spec() -> AppSpec<State> {
    AppSpec {
        #[cfg(not(target_arch = "wasm32"))]
        fonts: &*FONTS,
        #[cfg(target_arch = "wasm32")]
        fonts: &[UI_FACE],
        setup: Some(State::setup),
        poll: Some(State::poll),
        scenes: &[
            ("inbox", |_| {}),
            ("contact", |s| {
                s.sidebar_thread = Some(s.mail.threads[0].id.clone())
            }),
            ("dark", |s| s.device.theme = rune::ColorScheme::Dark),
            ("reader", |s| s.open(0)),
            ("meeting", demo::meeting),
            ("message-header", |s| {
                s.open(0);
                let m = &mut s.mail.threads[0].messages[0];
                m.sent = true;
                m.from = format!("Studio North <{}>", demo::ME);
                m.to = "Alex Morgan <alex.morgan@example.org>".into();
                m.cc = "Ksenia Park <ksenia.park@example.org>".into();
                m.body = "Hi Alex,\n\nThanks for the invitation. Can we meet on Tuesday to discuss the exhibition?\n\nBest,\nSam".into();
                s.toggle_header(0);
            }),
            ("inline", demo::inline),
            ("invitation", |s| demo::invitation(s, false)),
            ("cancellation", |s| demo::invitation(s, true)),
            ("html", demo::html),
            ("shipping", demo::shipping),
            ("conversation", |s| {
                s.mail.threads[6].messages[1].body.push_str("\n\nOn Tuesday, Sam wrote:\n> Could you send the details when you have a moment?\n>\n> Thanks,\n> Sam");
                s.open(6);
                s.expanded.insert(0);
            }),
            ("compose", |s| s.compose("new")),
            ("recipients", |s| {
                s.compose("new");
                s.editor.to.insert("a");
                s.update_recipients("To");
            }),
            ("attachments", |s| s.open(3)),
            ("attachments-dark", |s| {
                s.device.theme = rune::ColorScheme::Dark;
                s.open(3)
            }),
            ("attachment-preview", |s| {
                s.open(3);
                s.show(Panel::Attachment);
                s.preview = Some(demo::logo());
            }),
            ("pdf-tile", |s| s.open(15)),
            ("pdf-preview", |s| {
                s.open(15);
                s.show(Panel::Attachment);
                s.preview_file(s.current().unwrap().last().files[0].clone());
            }),
            ("compose-file", |s| {
                s.compose("new");
                s.editor.source.files.push(demo::guest_list());
            }),
            ("compose-image", |s| {
                s.edit(mail::Draft {
                    from: demo::ME.into(),
                    to: "Jane Doe".into(),
                    subject: "Rescheduling: Onboarding Issue Project meeting".into(),
                    body: "Hi Jane,\nI need to reschedule our meeting about the onboarding issue project, originally set for Tuesday, Oct 13 at 10:00 AM.\n\nHere are two options:\n\n       1. Friday, Oct 9 at 3:00 PM\n       2. Wednesday, Oct 14 at 2:00 PM\n\nThanks for being flexible.\nWe can use my Zoom link. Looking forward to it!\n\nBest,\nSam".into(),
                    files: vec![demo::logo()],
                    ..mail::Draft::default()
                });
            }),
            ("reply", |s| {
                s.open(0);
                s.compose("all")
            }),
            ("command", |s| s.show(Panel::Commands)),
            ("folders", |s| s.show(Panel::Folders)),
            ("splits", |s| {
                s.mail.splits = vec!["from:alex".into(), "is:starred".into()]
            }),
            ("split-settings", |s| {
                s.device.theme = rune::ColorScheme::Dark;
                s.set_split("from:github.com", true);
                s.show(Panel::SplitSettings);
            }),
            ("preferences", |s| s.show(Panel::Preferences)),
            ("shortcuts", |s| s.show(Panel::Shortcuts)),
            ("snippets", |s| s.show(Panel::Snippets)),
            ("schedule", |s| {
                s.compose("reply");
                s.show(Panel::Schedule)
            }),
            ("scheduled", |s| {
                s.compose("reply");
                s.editor.body.insert("Thanks, Alex. Thursday works for me.");
                s.editor.source.files.push(demo::guest_list());
                s.show(Panel::Schedule);
                s.deliver(false, false, Some(mail::now() + 3600));
                s.choose(mail::Folder::Outbox);
                s.preview_schedule(s.mail.features.jobs.last().unwrap().clone());
            }),
            ("draft", |s| {
                s.choose(mail::Folder::Drafts);
                s.open(0)
            }),
            ("remind", |s| s.show(Panel::Remind)),
            ("remind-time", |s| {
                s.device.theme = rune::ColorScheme::Dark;
                s.show(Panel::Remind);
                s.input.replace_text("tomorrow at 3pm");
            }),
            ("search", |s| s.show(Panel::Search)),
            ("search-dark", |s| {
                s.device.theme = rune::ColorScheme::Dark;
                s.show(Panel::Search);
            }),
            ("accounts", |s| s.show(Panel::Accounts)),
            ("settings", |s| s.settings_cursor = Some(0)),
            ("calendar", |s| s.choose(mail::Folder::Calendar)),
            ("event", |s| {
                s.choose(mail::Folder::Calendar);
                s.event = 2;
                s.event_id = s.mail.events[2].id.clone();
                s.event_anchor = "event-2".into();
                s.show(Panel::Event);
            }),
            ("selected", |s| {
                s.select(0, false);
                s.select(3, true)
            }),
        ],
        ..AppSpec::new("Iridium", (1440., 900.), State::demo, ui::view)
    }
}

fn app(spec: AppSpec<State>) -> App<State> {
    let app = App::new(spec).on_key_capture(State::key);
    #[cfg(not(target_arch = "wasm32"))]
    let app = app.settle_ready(std::time::Duration::from_secs(5), |s| {
        s.editor.pending_files == 0
            && s.attachment_images.settled()
            && s.favicons.settled()
            && s.pdf.settled()
    });
    #[cfg(target_os = "macos")]
    let app = app.titlebar(rune::Titlebar::new(34.));
    app
}

#[cfg_attr(
    all(target_arch = "wasm32", not(test)),
    wasm_bindgen::prelude::wasm_bindgen(start)
)]
pub fn start() {
    app(spec()).run()
}
