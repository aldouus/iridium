use super::*;
use crate::mime;
use rune::{Align, Side};

fn detail(glyph: &'static Icon, content: El, p: Palette) -> El {
    row()
        .w_full()
        .gap(13.)
        .child(icon(glyph, 16.).color(p.soft))
        .child(col().w(0.).grow(1.).child(content))
}

fn external(key: &str, name: &str, url: &str, p: Palette) -> El {
    let url = url.to_owned();
    button(key, name, p)
        .h(30.)
        .px(8.)
        .child(line(name, 12.5, MEDIUM, p.ink))
        .on_press(move |s: &mut State, tx: &mut Tx| {
            if tx.open_url(&url).is_err() {
                s.toast("Iridium could not open the link.");
            }
        })
}

pub(crate) fn popover(s: &State, l: Layout) -> El {
    let Some(e) = s.selected_event() else {
        return el();
    };
    let p = l.p;
    let bg = if p.dark { gray(54) } else { p.bg };
    let w = 464_f32.min(l.w - 24.);
    let mut head = row()
        .center_y()
        .w_full()
        .gap(14.)
        .child(el().size(10., 10.).radius(2.).fill(paint(e).0))
        .child(line(&e.title, 16., REGULAR, p.ink).grow(1.))
        .child(
            button("event-close", "Close event", p)
                .size(26., 26.)
                .child(icon(&CLOSE, 15.).color(p.soft))
                .on_press(|s: &mut State| s.back()),
        );
    head = head.px(18.).h(52.);
    let date = stamp(e.start, "%a, %b %-d");
    let time = if e.all_day {
        format!("{date}  ·  All day")
    } else {
        format!(
            "{date}  ·  {} – {}",
            stamp(e.start, "%-I:%M %p"),
            stamp(
                e.end,
                if stamp(e.start, "%F") == stamp(e.end, "%F") {
                    "%-I:%M %p"
                } else {
                    "%b %-d, %-I:%M %p"
                }
            )
        )
    };
    let mut content = col()
        .key("event-content")
        .w_full()
        .px(20.)
        .py(6.)
        .gap(15.)
        .child(detail(&CLOCK, label(time, 12.5, REGULAR, p.ink).wrap(), p));
    let blue = if p.dark {
        Color::srgb_u8(128, 204, 250)
    } else {
        Color::srgb_u8(19, 102, 172)
    };
    let cancelled = s.agenda.popover.is_some()
        && e.id.is_empty()
        && s.reading_invite()
            .is_some_and(|i| i.cancelled && i.event.same_occurrence(e));
    if cancelled {
        content = content.child(detail(
            &CALENDAR,
            label("Event has been canceled", 12.5, MEDIUM, p.ink),
            p,
        ));
    } else if mime::web_url(&e.meeting) {
        let link = e.meeting.trim_start_matches("https://");
        content = content.child(detail(
            &VIDEO,
            row()
                .center_y()
                .w_full()
                .gap(8.)
                .child(line(link, 12., REGULAR, blue).w(0.).grow(1.))
                .child(
                    external("join-meeting", "Join Meeting", &e.meeting, p).fill(if p.dark {
                        gray(90)
                    } else {
                        gray(233)
                    }),
                ),
            p,
        ));
    }
    if !e.place.is_empty() && e.place != e.meeting {
        content = content.child(detail(
            &PIN,
            label(&e.place, 12.5, REGULAR, p.ink).wrap_anywhere(),
            p,
        ));
    }
    if !e.guests.is_empty() {
        let mut guests = col().w_full().gap(10.);
        for g in &e.guests {
            let name = if g.name.is_empty() { &g.email } else { &g.name };
            let mut avatar = el()
                .size(20., 20.)
                .radius(10.)
                .center()
                .fill(p.rule)
                .child(icon(&USER, 14.).color(p.muted));
            if g.response == "accepted" {
                avatar = avatar.child(
                    el().absolute(13., 11.)
                        .size(10., 10.)
                        .radius(5.)
                        .center()
                        .fill(Color::srgb_u8(55, 200, 154))
                        .child(icon(&CHECK, 8.).color(gray(20))),
                );
            }
            let mut guest = row()
                .w_full()
                .center_y()
                .gap(8.)
                .child(avatar)
                .child(line(name, 12.5, REGULAR, p.ink).help(&g.email));
            if g.organizer || g.optional {
                guest = guest.child(label(
                    if g.organizer {
                        "(organizer)"
                    } else {
                        "(optional)"
                    },
                    12.,
                    REGULAR,
                    p.muted,
                ));
            }
            guests = guests.child(guest);
        }
        content = content.child(detail(&USER, guests, p));
    }
    if !e.description.is_empty() {
        let mut notes = text(&e.description)
            .font(ui_font(12.5, REGULAR).lh(17.))
            .color(p.ink)
            .wrap_anywhere()
            .selectable(true)
            .w_full();
        let mut offset = 0;
        let mut spans = vec![];
        for url in mime::links(&e.description) {
            let Some(pos) = e.description[offset..].find(url) else {
                continue;
            };
            let start = offset + pos;
            offset = start + url.len();
            notes = notes.link(rune::Link::new(start..offset, url.to_owned()));
            spans.push(rune::Span::new(start, offset).color(blue));
        }
        content = content.child(detail(
            &MENU,
            notes.spans(spans).on_link(|_: &mut State, url, tx| {
                let _ = tx.open_url(url);
            }),
            p,
        ));
    }
    if mime::web_url(&e.url) {
        content = content.child(external("google-calendar", "Open in Calendar", &e.url, p));
    }
    let invitation = e.invitation();
    let remaining =
        (l.h - if invitation.is_some() { 144. } else { 90. } - if l.phone { 55. } else { 0. })
            .max(70.);
    let mut card = col()
        .key("event-popover")
        .role("region")
        .label(&e.title)
        .anchored(
            &s.event_anchor,
            if s.panel == Panel::Day {
                Side::Bottom
            } else if s.agenda.popover.is_some() {
                Side::Left
            } else if l.phone || s.day.is_some() {
                Side::Bottom
            } else {
                Side::Right
            },
            Align::Center,
            12.,
        )
        .anchored_in(if s.panel == Panel::Day {
            "day-sidebar".into()
        } else {
            format!("surface-{:?}", s.screen)
        })
        .anchored_margin(10.)
        .w(w)
        .fill(bg)
        .border(1., p.rule)
        .radius(12.)
        .shadow(3., 22., gray(0).alpha(0.26))
        .child(head)
        .child(content.max_h(remaining).scroll(ScrollSpec {
            stick_bottom: false,
        }))
        .child(el().h(12.));
    if let Some(guest) = invitation {
        let mut footer = row()
            .w_full()
            .h(55.)
            .center_y()
            .px(20.)
            .gap(8.)
            .child(label(
                if s.pending_rsvp.as_ref() == Some(&e.id) {
                    "Saving…"
                } else {
                    "RSVP"
                },
                12.,
                REGULAR,
                p.muted,
            ));
        for (status, name) in [
            ("accepted", "Yes"),
            ("tentative", "Maybe"),
            ("declined", "No"),
        ] {
            let mut choice = button(&format!("rsvp-{status}"), name, p)
                .h(32.)
                .px(11.)
                .child(label(name, 14., MEDIUM, blue))
                .on_press(move |s: &mut State| s.respond(status));
            if guest.response == status {
                choice = choice.fill(p.selected);
            }
            footer = footer.child(choice);
        }
        card = card.child(rule(p)).child(footer);
    }
    card
}
