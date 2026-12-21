use super::*;
use crate::remote_images::RemoteImage;
use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD as B64};
use chrono::{Datelike, TimeZone};

static PARTY: std::sync::LazyLock<File> = std::sync::LazyLock::new(|| {
    let data = include_bytes!("sparklers.jpg");
    File {
        name: "sparklers.jpg".into(),
        mime: "image/jpeg".into(),
        size: data.len() as u64,
        data: B64.encode(data).into(),
        ..File::default()
    }
});

fn date_line(e: &Event) -> String {
    let Some(start) = Local.timestamp_opt(e.start, 0).single() else {
        return String::new();
    };
    let n = start.day();
    let suffix = match (n / 10, n % 10) {
        (1, _) => "th",
        (_, 1) => "st",
        (_, 2) => "nd",
        (_, 3) => "rd",
        _ => "th",
    };
    let date = format!("{}{}, {}", start.format("%A, %B %-d"), suffix, start.year());
    if e.all_day {
        let last = (e.end - 1).max(e.start);
        return if stamp(last, "%F") == stamp(e.start, "%F") {
            format!("{date} · All day")
        } else {
            format!("{date} – {} · All day", stamp(last, "%B %-d, %Y"))
        };
    }
    let end = if stamp(e.end, "%F") == stamp(e.start, "%F") {
        "%-I:%M %p"
    } else {
        "%a, %b %-d at %-I:%M %p"
    };
    format!(
        "{date} at {} – {} {}",
        start.format("%-I:%M %p"),
        stamp(e.end, end),
        zone_label(start)
    )
}

fn participants(s: &State, e: &Event) -> String {
    let mut guests = e
        .guests
        .iter()
        .filter(|g| !g.organizer)
        .map(|g| {
            if g.me
                || s.email().eq_ignore_ascii_case(&g.email)
                || s.mail
                    .aliases
                    .iter()
                    .any(|a| a.eq_ignore_ascii_case(&g.email))
            {
                "Me"
            } else if !g.name.is_empty() {
                &g.name
            } else {
                &g.email
            }
        })
        .collect::<Vec<_>>();
    if guests.is_empty()
        && let Some(g) = e.guests.iter().find(|g| g.organizer)
    {
        guests.push(if g.name.is_empty() { &g.email } else { &g.name });
    }
    guests.join(", ")
}

fn info(text_value: &str, p: Palette) -> El {
    let mut item = text(text_value.to_string())
        .font(TextStyle::new(14., REGULAR).lh(24.))
        .w_full()
        .wrap_anywhere()
        .selectable(true)
        .color(p.ink);
    let mut offset = 0;
    let mut spans = vec![];
    for url in crate::mime::links(text_value) {
        let Some(n) = text_value[offset..].find(url) else {
            continue;
        };
        let start = offset + n;
        offset = start + url.len();
        item = item.link(rune::Link::new(start..offset, url.to_owned()).help(url.to_owned()));
        spans.push(rune::Span::new(start, offset).color(html::blue(p.dark)));
    }
    item.spans(spans).on_link(|s: &mut State, url, tx| {
        if tx.open_url(url).is_err() {
            s.toast("Iridium could not open the link.");
        }
    })
}

fn field(name: &str, value: El, indent: f32, p: Palette) -> El {
    row()
        .w_full()
        .child(label(name, 14., MEDIUM, p.ink).pt(2.).w(indent))
        .child(col().w(0.).grow(1.).child(value))
}

fn cover(s: &State, l: Layout, m: &Letter, invite: &Invitation, width: f32, key: &str) -> El {
    let p = l.p;
    let e = &invite.event;
    let party = e
        .title
        .to_lowercase()
        .split(|c: char| !c.is_alphabetic())
        .any(|word| {
            matches!(
                word,
                "party"
                    | "celebration"
                    | "birthday"
                    | "festivities"
                    | "fireworks"
                    | "gala"
                    | "christmas"
            )
        });
    let mut remote = None;
    let file = match &invite.cover {
        Some(ImageSource::Part(i)) => m.files.get(*i),
        Some(ImageSource::Remote(url)) => match s.message_image(url) {
            RemoteImage::Ready(file) => Some(file),
            RemoteImage::Loading => None,
            RemoteImage::Manual => {
                remote = Some(url.clone());
                None
            }
        },
        None if party => Some(&*PARTY),
        _ => None,
    };
    let mut art = col().w_full().corners([5., 5., 0., 0.]);
    if let Some(image) = file.and_then(|f| s.attachment_images.cover(f, s.images.as_ref()?)) {
        art = art
            .h(width * 0.275)
            .pixels_fit(image.pixels(), rune::SurfaceFit::Fill);
        if invite.cancelled {
            art = art.child(
                row()
                    .absolute(16., 16.)
                    .h(30.)
                    .px(9.)
                    .center_y()
                    .radius(4.)
                    .fill(gray(250).alpha(0.96))
                    .border(1., gray(218))
                    .shadow(1., 5., gray(0).alpha(0.18))
                    .child(label("Event has been canceled", 14., MEDIUM, gray(54))),
            );
        }
    } else {
        let mut title = col().w(0.).grow(1.).gap(3.);
        if invite.cancelled {
            title = title.child(label("Event has been canceled", 13., MEDIUM, p.ink));
        }
        title = title.child(
            label(&e.title, 16., REGULAR, p.ink)
                .w_full()
                .wrap_anywhere(),
        );
        art = art
            .px(if l.phone { 14. } else { 24. })
            .py(16.)
            .fill(if p.dark { gray(42) } else { gray(234) })
            .child(
                row()
                    .w_full()
                    .center_y()
                    .gap(15.)
                    .child(icon(&CALENDAR, 22.).color(p.muted))
                    .child(title),
            );
        if let Some(url) = remote {
            art = art.child(
                row().child(
                    button(&format!("{key}-cover"), "Load event image", p)
                        .mt(8.)
                        .h(26.)
                        .child(label("Load event image", 13., REGULAR, p.muted))
                        .on_press(move |s: &mut State| s.load_external_image(&url)),
                ),
            );
        }
    }
    art.key(format!("{key}-art"))
}

pub(super) fn card(
    s: &State,
    l: Layout,
    m: &Letter,
    i: usize,
    n: usize,
    invite: &Invitation,
) -> El {
    let key = format!("invite-{i}-{n}");
    let p = l.p;
    let width = body_width(s, l);
    let compact = width < 450.;
    let pad = if compact { 14. } else { 24. };
    let indent = if compact { 61. } else { 104. };
    let e = &invite.event;
    let matching = s.matching_event(invite);
    let mut details = col()
        .w_full()
        .px(pad)
        .py(if compact { 16. } else { 24. })
        .gap(if compact { 10. } else { 16. })
        .fill(if p.dark { gray(34) } else { gray(245) })
        .corners([0., 0., 5., 5.])
        .child(field("When", info(&date_line(e), p), indent, p));
    let place = if e.place.is_empty() { &e.url } else { &e.place };
    if !place.is_empty() {
        details = details.child(field("Where", info(place, p), indent, p));
    }
    let guests = participants(
        s,
        if e.guests.is_empty() {
            matching.unwrap_or(e)
        } else {
            e
        },
    );
    if !guests.is_empty() {
        details = details.child(field("Who", info(&guests, p), indent, p));
    }
    let description = e.description.trim();
    if !description.is_empty() {
        let chars = ((width - 2. * pad - indent) / 7.2).max(10.) as usize;
        let lines = description
            .lines()
            .map(|s| s.chars().count().max(1).div_ceil(chars))
            .sum::<usize>();
        let limit = if compact { 6 } else { 10 };
        let more = lines > limit;
        let open = s.expanded_invites.contains(&(i, n));
        let mut text = info(description, p).key(format!("{key}-description"));
        if more && !open {
            text = text.max_lines(limit);
        }
        let mut about = col().w_full().gap(12.).child(text);
        if more {
            let title = if open { "Show less" } else { "Show more" };
            about = about.child(
                row().child(
                    button(&format!("{key}-more"), title, p)
                        .h(26.)
                        .child(label(title, 14., REGULAR, p.muted))
                        .on_press(move |s: &mut State| {
                            if !s.expanded_invites.insert((i, n)) {
                                s.expanded_invites.remove(&(i, n));
                            }
                        }),
                ),
            );
        }
        details = details.child(field("About", about, indent, p));
    }
    let meeting = matching
        .map(|v| v.meeting.as_str())
        .filter(|u| !u.is_empty())
        .unwrap_or(&e.meeting);
    let mut actions = row().w_full().center_y().flex_wrap().gap(5.);
    let mut show_actions = false;
    if !invite.cancelled && crate::mime::web_url(meeting) {
        let url = meeting.to_owned();
        show_actions = true;
        actions = actions.child(
            button(&format!("{key}-join"), "Join Meeting", p)
                .fill(p.ink)
                .hover_fill(p.muted)
                .px(11.)
                .h(30.)
                .child(label("Join Meeting", 13., MEDIUM, p.bg))
                .on_press(move |s: &mut State, tx: &mut Tx| {
                    if tx.open_url(&url).is_err() {
                        s.toast("Iridium could not open the meeting link.");
                    }
                }),
        );
    }
    if s.screen == Screen::Reader
        && (l.aside == 0.
            || s.reading_invite()
                .is_none_or(|item| !std::ptr::eq(item, invite))
            || s.agenda_day().is_some_and(|day| day.date != day.origin))
    {
        show_actions = true;
        actions = actions.child(
            button(&format!("{key}-day"), "View day", p)
                .h(30.)
                .px(8.)
                .child(label("View day", 13., REGULAR, html::blue(p.dark)))
                .on_press(move |s: &mut State| {
                    s.message = i;
                    s.agenda.browse = None;
                    s.agenda.selected = Some((i, n));
                    if l.aside == 0. {
                        s.show(Panel::Day);
                    }
                }),
        );
    }
    if show_actions {
        details = details.child(actions);
    }
    if let Some(calendar) = matching
        && let Some(guest) = calendar.invitation()
    {
        let mut footer = row().w_full().center_y().gap(4.).child(
            label(
                if s.pending_rsvp.as_ref() == Some(&calendar.id) {
                    "Saving…"
                } else {
                    "RSVP"
                },
                13.,
                REGULAR,
                p.muted,
            )
            .w(indent.min(72.)),
        );
        for (status, name) in [
            ("accepted", "Yes"),
            ("tentative", "Maybe"),
            ("declined", "No"),
        ] {
            let id = calendar.id.clone();
            let mut choice = button(&format!("{key}-{status}"), name, p)
                .h(30.)
                .px(if compact { 5. } else { 10. })
                .child(label(name, 14., MEDIUM, html::blue(p.dark)))
                .on_press(move |s: &mut State| s.respond_to(id.clone(), status));
            if guest.response == status {
                choice = choice.fill(p.selected);
            }
            footer = footer.child(choice);
        }
        details = details.child(rule(p)).child(footer);
    }
    let mut card = col()
        .key(key.clone())
        .w_full()
        .mt(5.)
        .mb(8.)
        .child(cover(s, l, m, invite, width, &key))
        .child(details);
    if l.aside == 0.
        && !invite.cancelled
        && s.screen == Screen::Reader
        && let Some(day) = s.agenda_day()
    {
        let date = day.date;
        card = card.on_mount(move |s: &mut State, _| s.request_day(date));
    }
    card
}
