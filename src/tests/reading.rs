use super::*;
#[cfg(target_arch = "wasm32")]
use wasm_bindgen_test::wasm_bindgen_test as test;

fn rect(rt: &Runtime<State>, key: &str) -> [f32; 4] {
    rt.elements()
        .into_iter()
        .find(|e| e.key.as_deref() == Some(key))
        .unwrap_or_else(|| panic!("Missing {key}"))
        .rect
}

fn refresh(rt: &mut Runtime<State>) {
    rt.invalidate();
    rt.frame(0.);
    rt.frame(1. / 60.);
}

fn visible_text(rt: &Runtime<State>) -> String {
    rt.elements()
        .iter()
        .filter_map(|e| e.text.as_deref())
        .collect::<Vec<_>>()
        .join("\n")
}

#[test]
fn expand_all_keeps_each_quoted_history_independent() {
    let mut rt = runtime((1440., 1150.));
    let thread = &mut rt.state.mail.threads[0];
    thread.messages[0].body = "The first question".into();
    let mut reply = Letter {
        id: "reply".into(),
        from: "Sam <sam@example.org>".into(),
        sent: true,
        ..Letter::default()
    };
    mime::layout::decode(
        r#"<div>My first answer</div><br>
        <div class="gmail_quote gmail_quote_container">
          <div class="gmail_attr">On Friday, <a href="mailto:alex@example.org">Alex</a> wrote:<br></div>
          <blockquote class="gmail_quote">The first question
            <img src="https://example.org/quoted.png" alt="Quoted image">
            <blockquote>Older reply</blockquote>
          </blockquote>
        </div><div class="gmail_signature">-- <br>My signature</div>"#,
        &Default::default(),
        &mut reply,
    );
    let image_key = format!("inline-1-{}", reply.inline.as_ref().unwrap()[0].line);
    // Exercise the serialized layout, just as the reader does after a restart.
    let cached = serde_json::to_string(&reply).unwrap();
    thread.messages.push(serde_json::from_str(&cached).unwrap());
    let mut latest = Letter {
        id: "latest".into(),
        ..Letter::default()
    };
    // A previously cached layout has no information about the Gmail wrapper.
    mime::layout::decode(
        r#"<div>My final answer</div><div>On Monday, <a href="mailto:sam@example.org">Sam</a> wrote:</div>
           <blockquote><div>My first answer</div><blockquote>The first question</blockquote></blockquote>"#,
        &Default::default(),
        &mut latest,
    );
    thread.messages.push(latest);
    rt.state.open(0);
    refresh(&mut rt);
    assert!(!visible_text(&rt).contains("On Friday"));
    chord(&mut rt, Key::Text("O".into()), false, true);
    assert_eq!(rt.state.expanded.len(), 3);
    let text = visible_text(&rt);
    for value in [
        "The first question",
        "My first answer",
        "My signature",
        "My final answer",
    ] {
        assert_eq!(text.matches(value).count(), 1, "{text}");
    }
    assert!(!text.contains("wrote:") && !text.contains("Older reply"));
    assert!(rt.find("quoted-text-0").is_none());
    assert!(rt.find("quoted-text-2").is_some());
    assert!(rt.find(&image_key).is_none());
    let closed = rect(&rt, "letter-1");
    click(&mut rt, "quoted-text-1");
    let text = visible_text(&rt);
    assert!(text.contains("Older reply") && text.contains("On Friday"));
    assert!(!text.contains("On Monday"));
    assert!(rt.find(&image_key).is_some());
    assert!(rect(&rt, "letter-1")[3] > closed[3]);
    click(&mut rt, "message-1");
    assert!(rt.find("header-details-1").is_some());
    assert!(visible_text(&rt).contains("Older reply"));
    click(&mut rt, "message-1");
    click(&mut rt, "quoted-text-1");
    assert_eq!(rect(&rt, "letter-1"), closed);
    click(&mut rt, "quoted-text-2");
    let text = visible_text(&rt);
    assert!(text.contains("On Monday") && !text.contains("On Friday"));
    assert_eq!(text.matches("The first question").count(), 2);
    assert_eq!(
        serde_json::to_string(&rt.state.current().unwrap().messages[1]).unwrap(),
        cached
    );
    rt.state.open(0);
    refresh(&mut rt);
    assert!(rt.state.revealed_history.is_empty());
    assert!(!visible_text(&rt).contains("On Monday"));
}

#[test]
fn quoted_history_distinguishes_the_signature_from_the_quoted_message() {
    let mut rt = runtime((390., 844.));
    for html in [
        r#"<div>Current text</div><div class="gmail_quote">
            <div>On Monday, Alex wrote:</div><br>
            <blockquote>Previous text</blockquote>
            <div class="gmail_signature">--<br>Current signature</div></div>"#,
        r#"<div>Current text<br>Current signature</div>
            <div style="margin-left: 4px"><div>On Friday, <b>Sam</b>&nbsp;wrote:</div><br>
            <blockquote>Previous text</blockquote><br></div>"#,
        r#"<div>Current text<br>Current signature</div><hr>
            <div style="padding:6px"><b>From:</b> Sam<br><b>Sent:</b> Friday<br><b>To:</b> Alex<br>
            <b>Subject:</b> New plans</div><div>Previous text</div>"#,
    ] {
        let m = &mut rt.state.mail.threads[0].messages[0];
        m.in_reply_to = "previous".into();
        m.body.clear();
        mime::layout::decode(html, &Default::default(), m);
        rt.state.open(0);
        refresh(&mut rt);
        let text = visible_text(&rt);
        assert!(
            text.contains("Current text") && text.contains("Current signature"),
            "{html}"
        );
        assert!(
            !text.contains("Previous text") && !text.contains("wrote:"),
            "{html}"
        );
        click(&mut rt, "quoted-text-0");
        assert!(visible_text(&rt).contains("Previous text"), "{html}");
        click(&mut rt, "quoted-text-0");
        assert_eq!(visible_text(&rt), text);
    }
}

#[test]
fn quoted_history_preserves_forwards_and_authored_quotations() {
    let mut rt = runtime((1440., 900.));
    for html in [
        r#"<div>For your review</div><div class="gmail_quote">
            <div class="gmail_attr">---------- Forwarded message ---------<br>From: Alex<br>Date: Tuesday<br>Subject: Notes</div>
            <p>Keep this text</p></div>"#,
        "<p>My favorite line</p><blockquote>Keep this text</blockquote><p>What do you think?</p>",
        "<div>On Monday, Pat wrote:</div><blockquote>Keep this text</blockquote>",
    ] {
        let m = &mut rt.state.mail.threads[0].messages[0];
        m.in_reply_to = "earlier".into();
        m.body.clear();
        mime::layout::decode(html, &Default::default(), m);
        rt.state.open(0);
        refresh(&mut rt);
        assert!(visible_text(&rt).contains("Keep this text"), "{html}");
        assert!(rt.find("quoted-text-0").is_none(), "{html}");
    }
}

#[test]
fn cached_layout_survives_a_restart_and_only_stale_messages_need_a_refresh() {
    let mut s = State::demo();
    demo::invitation(&mut s, true);
    let t = s.current().unwrap();
    let id = t.id.clone();
    let original = serde_json::to_string(t).unwrap();
    let saved = serde_json::from_str::<Thread>(&original).unwrap();
    assert_eq!(original, serde_json::to_string(&saved).unwrap());
    assert!(!saved.last().invitations.is_empty());
    assert!(!saved.last().layout.as_ref().unwrap().is_empty());
    s.mail.threads = vec![saved];
    s.device.session = "offline-test".into();
    s.open_id(id.clone());
    assert!(s.mail.recheck.is_empty());
    let m = &mut s.mail.threads[0].messages[0];
    let current = m.layout_version;
    m.layout_version = 1;
    s.open_id(id.clone());
    assert!(s.mail.recheck.remove(&id));
    let plain = Letter {
        layout_version: 1,
        layout: Some(Default::default()),
        links: vec!["https://example.org/details".into()],
        ..Letter::default()
    };
    assert!(!mime::layout::needs_refresh(&plain));
    let m = &mut s.mail.threads[0].messages[0];
    m.layout_version = current;
    m.incomplete = true;
    s.open_id(id.clone());
    assert!(s.mail.recheck.remove(&id));
    let m = &mut s.mail.threads[0].messages[0];
    m.incomplete = false;
    m.layout = None;
    s.open_id(id.clone());
    assert!(s.mail.recheck.contains(&id));
}

#[cfg_attr(not(target_arch = "wasm32"), tokio::test)]
#[cfg_attr(target_arch = "wasm32", test)]
async fn shipping_template_keeps_the_senders_layout_and_clickable_button_on_dark() {
    use futures::StreamExt;
    use std::sync::Arc;
    for width in [1440., 390., 320.] {
        let mut rt = runtime((width, 1100.));
        let (wake, mut ready) = futures::channel::mpsc::unbounded();
        rt.state.images = Some(Arc::new(rune::ImageCache::new(Arc::new(move || {
            let _ = wake.unbounded_send(());
        }))));
        demo::shipping(&mut rt.state);
        refresh(&mut rt);
        while !rt.state.attachment_images.settled() {
            ready.next().await.unwrap();
            refresh(&mut rt);
        }
        let elements = rt.elements();
        let fill = |key| {
            elements
                .iter()
                .find(|e| e.key.as_deref() == Some(key))
                .unwrap()
                .fill
        };
        assert_eq!(fill("workspace"), rune::Color::srgb(0x101010));
        assert_eq!(fill("letter-0"), rune::Color::srgb_u8(255, 255, 255));
        let marker = elements
            .iter()
            .find(|e| e.path.ends_with("/letter-0/#0"))
            .unwrap();
        assert_ne!(marker.fill, fill("letter-0"));
        assert_ne!(marker.fill, fill("workspace"));
        let [x, _, w, _] = rect(&rt, "html-0");
        let images = elements
            .iter()
            .filter(|e| {
                e.path.contains("/html-0/")
                    && e.key.as_deref().is_some_and(|k| k.starts_with("inline-"))
            })
            .collect::<Vec<_>>();
        assert_eq!(images.len(), 2);
        assert_eq!(images[0].rect[2], 28.);
        assert!((images[1].rect[2] - (w - 16.).min(584.)).abs() < 1.);
        let line = |text| {
            elements
                .iter()
                .find(|e| e.text.as_deref() == Some(text))
                .unwrap()
                .rect
        };
        let labels = ["Ordered", "Shipped", "Out for delivery", "Delivered"].map(line);
        for pair in labels.windows(2) {
            assert!(pair[0][0] + pair[0][2] <= pair[1][0] + 0.5);
            assert!((pair[0][1] + pair[0][3] / 2. - pair[1][1] - pair[1][3] / 2.).abs() < 1.);
        }
        for e in elements.iter().filter(|e| e.path.contains("/html-0/")) {
            let [left, _, size, _] = e.rect;
            assert!(left >= x - 1. && left + size <= x + w + 1., "{}", e.path);
            if let Some(value) = &e.text {
                assert!(!e.text_cut && !value.contains("https://"), "{value}");
            }
        }
        assert!(rt.find("message-links-0").is_none());
        let button = rt.find_by_role("link", "Track package").unwrap();
        let [bx, by, bw, bh] = button.rect;
        assert_eq!(button.fill, rune::Color::srgb_u8(255, 216, 20));
        assert!(bw > 100. && bw < 160. && bh >= 30.);
        // Both the label and its padding should open the sender URL once.
        for x in [bx + 7., bx + bw / 2.] {
            rt.pointer_down(x, by + bh / 2.);
            rt.pointer_up(x, by + bh / 2.);
            refresh(&mut rt);
            assert_eq!(
                rt.take_url_requests(),
                ["https://example.org/r?target=track&package=123"]
            );
        }
    }
}

#[test]
fn old_plain_fallback_refreshes_once_and_links_remain_available_offline() {
    let mut rt = runtime((1440., 900.));
    demo::shipping(&mut rt.state);
    let fresh = rt.state.current().unwrap().clone();
    let id = fresh.id.clone();
    let mut old = serde_json::to_value(&fresh).unwrap();
    let letter = old["messages"][0].as_object_mut().unwrap();
    letter.remove("layout_version");
    letter.insert("layout".into(), serde_json::json!([]));
    letter.insert("inline".into(), serde_json::json!([]));
    rt.state.mail.threads = vec![serde_json::from_value(old).unwrap()];
    rt.state.device.session = "offline-test".into();
    rt.state.open_id(id.clone());
    assert!(rt.state.mail.recheck.contains(&id));
    refresh(&mut rt);
    assert!(!visible_text(&rt).contains("?target=track"));
    click(&mut rt, "message-links-0");
    assert_eq!(rt.state.panel, Panel::Resources);
    assert!(
        rt.state
            .more_choices()
            .iter()
            .any(|(url, _)| url.contains("?target=track"))
    );
    press(&mut rt, Key::Escape);
    rt.state.mail.merge(vec![fresh], &[]);
    rt.state.open_id(id.clone());
    refresh(&mut rt);
    assert!(rt.state.mail.recheck.is_empty());
    assert!(rt.find("html-0").is_some());
    assert!(rt.find("message-links-0").is_none());
    let m = &mut rt.state.mail.threads[0].messages[0];
    mime::layout::decode("<p hidden>Empty</p>", &Default::default(), m);
    rt.state.open_id(id);
    assert!(rt.state.mail.recheck.is_empty());
}

#[test]
fn deep_html_stays_bounded_and_readable_after_a_cache_round_trip() {
    let mut m = Letter::default();
    let html = format!(
        r#"<div>Start</div>{}<script>secret</script><p hidden>hidden text</p>
            <img src="https://example.org/box.png" width="80">
            <a href="https://example.org/track">Track package</a>{}<div>End</div>"#,
        "<div style='padding:1px'><table><tr><td>".repeat(80),
        "</td></tr></table></div>".repeat(80),
    );
    mime::layout::decode(&html, &Default::default(), &mut m);
    let raw = serde_json::to_string(&m).unwrap();
    let saved: Letter = serde_json::from_str(&raw).unwrap();
    assert!(
        saved
            .layout
            .as_ref()
            .is_some_and(|layout| !layout.is_empty())
    );
    assert_eq!(saved.body, "Start\n\nTrack package\nEnd");
    assert!(raw.contains("https://example.org/track"));
    assert_eq!(saved.inline.as_ref().unwrap().len(), 1);
    let mut rt = runtime((390., 844.));
    rt.state.mail.threads[0].messages[0] = saved;
    rt.state.open(0);
    refresh(&mut rt);
    rt.find_by_role("link", "Track package").unwrap();
    assert!(visible_text(&rt).contains("End"));
}

#[test]
fn newsletter_styles_do_not_leak_from_unsupported_media_queries() {
    let mut m = Letter::default();
    mime::layout::decode(
        r#"<style>
            .before { display: none }
            @media (max-width:400px) { .unused {color:red} .story {display:none} }
            .after { display: none }
        </style>
        <div class="before">Hidden preheader</div>
        <p class="story">A <a style="display:inline-block" href="https://example.org">visible</a> story</p>
        <div class="after">Another hidden line</div>"#,
        &Default::default(),
        &mut m,
    );
    assert_eq!(m.body, "A visible story");
}

#[test]
fn cancellation_opens_calendar_on_its_day_without_writing_to_it() {
    let mut rt = runtime((1440., 1100.));
    demo::invitation(&mut rt.state, true);
    let message = &mut rt.state.mail.threads[0].messages[0];
    message.invitations[0].event.meeting = "https://meet.google.com/abc-defg-hij".into();
    refresh(&mut rt);
    let state = &rt.state;
    let day = state.agenda_day().unwrap();
    assert_eq!(day.date.to_string(), "2026-12-16");
    assert!(day.invite.unwrap().cancelled);
    assert!(rt.find("context").is_none());
    assert!(rt.find("invite-0-0-accepted").is_none());
    assert!(rt.find("invite-0-0-join").is_none());
    assert!(rt.find("file-message-0-0").is_none());
    assert!(rt.find("message-links-0").is_none());
    assert!(rt.find("agenda-all-0").is_some());
    let event = rect(&rt, "agenda-invite");
    let sidebar = rect(&rt, "day-sidebar");
    let card = rect(&rt, "invite-0-0");
    assert!(card[0] + card[2] < sidebar[0] && event[0] > sidebar[0]);
    assert!((event[3] - 153.).abs() < 1.);
    let h = rect(&rt, "invite-0-0-description")[3];
    click(&mut rt, "invite-0-0-more");
    assert!(rect(&rt, "invite-0-0-description")[3] > h);
    click(&mut rt, "invite-0-0-more");
    assert_eq!(rect(&rt, "invite-0-0-description")[3], h);
    click(&mut rt, "agenda-next");
    assert!(rt.find("agenda-invite").is_none());
    assert_eq!(
        rt.state.agenda_day().unwrap().date.to_string(),
        "2026-12-17"
    );
    click(&mut rt, "agenda-prev");
    assert!(rt.find("agenda-invite").is_some());
    click(&mut rt, "agenda-invite");
    assert!(rt.find("event-popover").is_some());
    assert!(rt.find("rsvp-accepted").is_none());
    assert!(rt.find("join-meeting").is_none());
    press(&mut rt, Key::Escape);
    click(&mut rt, "back");
    assert!(rt.find("context").is_some());
    assert!(rt.find("day-sidebar").is_none());
    assert_eq!(rt.state.mail.events.len(), 1);
    assert!(rt.state.mail.queue.is_empty());
}

#[test]
fn invitation_uses_only_the_matching_google_event_for_rsvp() {
    let mut rt = runtime((1440., 900.));
    demo::invitation(&mut rt.state, false);
    refresh(&mut rt);
    click(&mut rt, "invite-0-0-join");
    assert_eq!(
        rt.take_url_requests(),
        ["https://meet.google.com/abc-defg-hij"]
    );
    click(&mut rt, "invite-0-0-accepted");
    assert_eq!(
        rt.state.mail.events[1].invitation().unwrap().response,
        "accepted"
    );
    click(&mut rt, "agenda-invite");
    let popover = rect(&rt, "event-popover");
    assert!(popover[0] + popover[2] <= rect(&rt, "agenda-invite")[0]);
    click(&mut rt, "rsvp-tentative");
    assert_eq!(
        rt.state.mail.events[1].invitation().unwrap().response,
        "tentative"
    );
    click(&mut rt, "event-close");
    rt.state.mail.events[1].ical_uid = "unrelated".into();
    refresh(&mut rt);
    assert!(rt.find("invite-0-0-accepted").is_none());
    let event = rect(&rt, "agenda-invite");
    let collision = rect(&rt, "agenda-event-0");
    assert!(collision[0] + collision[2] <= event[0]);
}

#[test]
fn phone_agenda_and_popover_return_to_the_same_message() {
    let mut rt = runtime((390., 844.));
    demo::invitation(&mut rt.state, false);
    refresh(&mut rt);
    assert!(rt.find("day-sidebar").is_none());
    click(&mut rt, "invite-0-0-day");
    assert!(rt.find("agenda-invite").is_some());
    click(&mut rt, "agenda-invite");
    let r = rect(&rt, "event-popover");
    assert!(r[0] >= 0. && r[0] + r[2] <= 390.);
    click(&mut rt, "event-close");
    assert!(rt.find("agenda-close").is_some());
    click(&mut rt, "agenda-close");
    assert_eq!(rt.state.screen, Screen::Reader);
    assert!(rt.find("day-sidebar").is_none());
}

#[test]
fn reminder_phrase_previews_and_applies_only_the_selected_time() {
    let mut rt = runtime((1440., 900.));
    type_text(&mut rt, "h");
    type_text(&mut rt, "tomorrow at");
    assert!(rt.find("time-hint").is_some());
    assert!(rt.find("choice-0").is_none());
    assert!(rt.find("agenda-scheduled-time").is_none());
    assert!(rt.find("agenda-now").is_some());
    press(&mut rt, Key::Enter);
    assert_eq!(rt.state.panel, Panel::Remind);
    assert!(rt.state.mail.features.jobs.is_empty());
    type_text(&mut rt, " 3pm");
    let due = when("tomorrow at 3pm").unwrap();
    assert!(visible_text(&rt).contains("3:00 PM"));
    assert_eq!(rt.state.agenda_day().unwrap().focus, Some(due));
    assert!(rt.find("agenda-scheduled-time").is_some());
    press(&mut rt, Key::Down);
    assert_eq!(rt.state.choices()[rt.state.menu].0, "30m");
    assert!((rt.state.agenda_day().unwrap().focus.unwrap() - now() - 1800).abs() <= 1);
    press(&mut rt, Key::Up);
    press(&mut rt, Key::Tab);
    press(&mut rt, Key::Enter);
    assert_eq!(rt.state.panel, Panel::None);
    let job = rt.state.mail.features.jobs.last().unwrap();
    assert_eq!(job.due, due);
    assert!(!job.cancel_on_reply);
}

#[test]
fn send_later_and_reschedule_accept_typed_times() {
    for w in [1440., 320.] {
        let mut rt = runtime((w, 844.));
        type_text(&mut rt, "r");
        rt.state.editor.body.insert("Schedule test");
        chord(&mut rt, Key::Command('l'), true, true);
        type_text(&mut rt, "tomorrow at 3pm");
        assert!(visible_text(&rt).contains("3:00 PM"));
        click(&mut rt, "choice-0");
        let job = rt.state.mail.features.jobs.last().unwrap();
        assert_eq!(job.due, when("tomorrow at 3pm").unwrap());
        assert!(job.cancel_on_reply);

        let id = job.id.clone();
        rt.state.choose(Folder::Outbox);
        refresh(&mut rt);
        click(&mut rt, &format!("scheduled-{id}"));
        click(&mut rt, "reschedule");
        type_text(&mut rt, "next week at noon");
        press(&mut rt, Key::Enter);
        assert_eq!(rt.state.mail.features.jobs.len(), 1);
        let updated = &rt.state.mail.features.jobs[0];
        assert_eq!(updated.id, id);
        assert_eq!(updated.due, when("next week at noon").unwrap());
        assert!(updated.cancel_on_reply);
    }
}

#[test]
fn stale_default_time_falls_back_to_a_valid_preset() {
    let mut rt = runtime((1440., 900.));
    rt.state.mail.default_reminder = "December 3, 2020 at 3pm".into();
    type_text(&mut rt, "h");
    assert_eq!(rt.state.choices()[0].0, "30m");
    type_text(&mut rt, "tomorrow at");
    click(&mut rt, "choice-2");
    assert!((rt.state.mail.features.jobs[0].due - now() - 7200).abs() < 5);
}

#[test]
fn dialogs_share_the_command_backdrop() {
    for w in [390., 1440.] {
        let mut rt = runtime((w, 844.));
        rt.state.show(Panel::Commands);
        refresh(&mut rt);
        let expected = backdrop(&rt);
        assert!(expected.1.a > 0.);
        for panel in [
            Panel::Remind,
            Panel::Schedule,
            Panel::Label,
            Panel::Move,
            Panel::Snippets,
            Panel::SplitSettings,
            Panel::Preferences,
        ] {
            rt.state.show(panel);
            refresh(&mut rt);
            assert_eq!(backdrop(&rt), expected, "{panel:?}");
        }
        if w > 390. {
            press(&mut rt, Key::Escape);
            rt.state.compose("new");
            rt.state.detached = true;
            refresh(&mut rt);
            assert_eq!(backdrop(&rt), expected);
            rt.state.show(Panel::Schedule);
            refresh(&mut rt);
            assert_eq!(backdrop(&rt), expected);
        }
    }
}

#[test]
fn schedule_preview_tracks_the_time_picker_and_preserves_the_main_calendar() {
    let mut rt = runtime((1440., 900.));
    rt.state.week = 3;
    rt.state.compose("new");
    rt.state.show(Panel::Schedule);
    rt.state.menu = 2;
    refresh(&mut rt);
    let day = rt.state.agenda_day().unwrap();
    assert_eq!(day.focus, when("tomorrow"));
    assert!(rt.find("agenda-scheduled-time").is_some());
    let d = rect(&rt, "dialog-Schedule");
    assert!(d[0] + d[2] < rect(&rt, "day-sidebar")[0]);
    rt.state.menu = 3;
    refresh(&mut rt);
    assert_eq!(rt.state.agenda_day().unwrap().focus, when("next week"));
    press(&mut rt, Key::Escape);
    assert!(rt.find("day-sidebar").is_none());
    assert_eq!(rt.state.week, 3);
}

#[test]
fn html_keeps_links_in_place_and_footer_images_in_a_row() {
    for w in [1440., 390., 320.] {
        let mut rt = runtime((w, 920.));
        demo::html(&mut rt.state);
        refresh(&mut rt);
        let m = rt.state.current().unwrap().last();
        assert!(!m.body.contains("hidden"));
        let indices = m
            .inline
            .as_ref()
            .unwrap()
            .iter()
            .map(|i| format!("inline-0-{}", i.line))
            .collect::<Vec<_>>();
        let images: Vec<_> = indices.iter().map(|key| rect(&rt, key)).collect();
        assert_eq!(images.len(), 4);
        assert!(images[1][1] == images[2][1] && images[1][1] == images[3][1]);
        assert!(images[1][0] < images[2][0] && images[2][0] < images[3][0]);
        let content = rect(&rt, "html-0");
        assert!(images[3][0] + images[3][2] <= content[0] + content[2] + 0.5);
        assert!(rt.find("message-links-0").is_none());
        let url = "https://example.org/unsubscribe";
        let [x, y, _, _] = rt
            .find_by_role("link", "Unsubscribe or manage notification preferences")
            .unwrap()
            .rect;
        rt.pointer_down(x + 2., y + 4.);
        rt.pointer_up(x + 2., y + 4.);
        rt.frame(1. / 60.);
        assert_eq!(rt.take_url_requests(), [url]);
        click(&mut rt, &indices[1]);
        assert_eq!(rt.take_url_requests(), ["https://example.org/news"]);
    }
}

#[test]
fn newsletter_preserves_blank_paragraphs_and_line_spacing() {
    let mut rt = runtime((1440., 1000.));
    let message = &mut rt.state.mail.threads[0].messages[0];
    let html = r#"<body style="font-size:14px;line-height:24px">
        <p style="margin:0">Greeting</p>
        <p style="margin:0"><span>&nbsp;</span></p>
        <p style="margin:0">First paragraph</p>
        <br>
        <p style="margin:0">Second paragraph</p>
        <div>   </div>
        <div style="display:none">&nbsp;</div>
        <p style="margin:0">Signature</p></body>"#;
    mime::layout::decode(html, &Default::default(), message);
    rt.state.open(0);
    refresh(&mut rt);
    let elements = rt.elements();
    let top = |label| {
        elements
            .iter()
            .find(|e| e.text.as_deref() == Some(label))
            .unwrap()
            .rect[1]
    };
    assert_eq!(top("First paragraph") - top("Greeting"), 48.);
    assert_eq!(top("Second paragraph") - top("First paragraph"), 48.);
    assert_eq!(top("Signature") - top("Second paragraph"), 24.);
}

#[test]
fn newsletter_links_use_the_link_color_unless_the_sender_styles_them() {
    use mime::layout::Content;
    let mut m = Letter::default();
    mime::layout::decode(
        r##"<body style="color:#191919">More information
            <a href="https://example.org/visit">here</a>
            <a href="https://example.org/help" style="color:#116655">Help</a>
            <a href="https://example.org/news" style="color:inherit">News</a></body>"##,
        &Default::default(),
        &mut m,
    );
    let Content::Text(runs) = &m.layout.as_deref().unwrap()[0].content else {
        panic!("Expected inline text and links");
    };
    assert_eq!(runs[0].font.color, Some([25; 3]));
    assert_eq!(runs[1].font.color, None);
    assert_eq!(runs[2].font.color, Some([17, 102, 85]));
    assert_eq!(runs[3].font.color, Some([25; 3]));
}

#[test]
fn centered_newsletter_keeps_body_text_left_aligned() {
    use mime::layout::{Alignment, Block, Content};
    fn text_alignment(blocks: &[Block], text: &str) -> Option<Alignment> {
        blocks.iter().find_map(|block| match &block.content {
            Content::Text(runs) if runs.iter().any(|run| run.text == text) => {
                Some(block.frame.align)
            }
            Content::Column(body) | Content::Row(body) => text_alignment(body, text),
            _ => None,
        })
    }
    for (start, end) in [
        ("<center>", "</center>"),
        (r#"<table><tr><td align="center">"#, "</td></tr></table>"),
        (r#"<div style="text-align:center">"#, "</div>"),
    ] {
        let mut message = Letter::default();
        let html = format!(
            r#"{start}
            <table width="550"><tr><td>
                <p>Dear reader,</p>
                <p align="left">Left</p>
                <p style="text-align:right">Right</p>
                <p style="text-align:center">Centered footer</p>
            </td></tr></table>
            <table style="text-align:center"><tr><td>Centered cell</td></tr></table>
            <div style="max-width:550px;margin:0 auto"><p>Column body</p></div>
            <div style="width:550px;text-align:center"><p>Centered column</p></div>
            <p style="text-align:justify">Justified copy</p>
            {end}"#
        );
        mime::layout::decode(&html, &Default::default(), &mut message);
        let blocks = message.layout.as_deref().unwrap();
        for (label, expected) in [
            ("Left", Alignment::Left),
            ("Right", Alignment::Right),
            ("Centered footer", Alignment::Center),
            ("Centered cell", Alignment::Center),
            ("Dear reader,", Alignment::Auto),
            ("Column body", Alignment::Auto),
            ("Centered column", Alignment::Center),
            ("Justified copy", Alignment::Left),
        ] {
            assert_eq!(
                text_alignment(blocks, label),
                Some(expected),
                "{start} {label}"
            );
        }
    }
}

#[test]
fn centered_newsletter_positions_the_column_and_images_separately_from_the_text() {
    for w in [1440., 390., 320.] {
        let mut rt = runtime((w, 900.));
        let m = &mut rt.state.mail.threads[0].messages[0];
        m.files = vec![demo::logo()];
        let html = r#"<table width="100%"><tr><td align="center">
            <table width="550"><tr><td><img src="cid:mark" width="80"></td></tr>
            <tr><td style="padding:10px">
                <p>Dear reader,</p><p><a href="https://example.org/details">Details</a> about the event.</p>
            </td></tr><tr><td align="center"><img src="cid:mark" width="96"></td></tr></table>
            </td></tr></table>"#;
        mime::layout::decode(html, &[("mark".into(), 0)].into(), m);
        rt.state.open(0);
        refresh(&mut rt);
        let [x, _, width, _] = rect(&rt, "html-0");
        for key in ["inline-0-0", "inline-0-3"] {
            let [left, _, size, _] = rect(&rt, key);
            assert!((left + size / 2. - x - width / 2.).abs() < 1.);
        }
        let start = x + (width - 550.).max(0.) / 2. + 10.;
        let [_, y, _, h] = rt.find_by_role("link", "Details").unwrap().rect;
        rt.pointer_down(start + 3., y + h / 2.);
        rt.pointer_up(start + 3., y + h / 2.);
        refresh(&mut rt);
        assert_eq!(
            rt.take_url_requests(),
            ["https://example.org/details"],
            "width {w}"
        );
    }
}

#[test]
fn explicit_alignment_overrides_centered_images_and_long_html_links_wrap() {
    for w in [1440., 320.] {
        let mut rt = runtime((w, 900.));
        let m = &mut rt.state.mail.threads[0].messages[0];
        m.files = vec![demo::logo()];
        let url = format!("https://example.org/{}", "a".repeat(150));
        let html = format!(
            r#"<p><img src="cid:s" width="80"></p>
            <table width="1024"><tr><td align="left"><img width="80" src="cid:s"></td></tr>
            <tr><td style="text-align:right"><img width="80" src="cid:s"></td></tr></table>
            <p><a href="{url}">{url}</a></p>"#
        );
        mime::layout::decode(&html, &[("s".into(), 0)].into(), m);
        rt.state.open_id(rt.state.mail.threads[0].id.clone());
        refresh(&mut rt);
        let content = rect(&rt, "html-0");
        let left = rect(&rt, "inline-0-1");
        let right = rect(&rt, "inline-0-2");
        let center = rect(&rt, "inline-0-0");
        assert!((center[0] + center[2] * 0.5 - content[0] - content[2] * 0.5).abs() < 1.);
        assert!((left[0] - content[0]).abs() < 1.);
        assert!((right[0] + right[2] - content[0] - content[2]).abs() < 1.);
        let line = rt
            .elements()
            .into_iter()
            .find(|e| e.text.as_ref() == Some(&url))
            .unwrap();
        assert!(!line.text_cut && line.text_size.unwrap()[0] <= line.rect[2] + 1.);
    }
}
