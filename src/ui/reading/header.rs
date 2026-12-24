use super::*;
use mail_parser::{Addr, parsers::MessageStream};

fn people(header: &str) -> Vec<Addr<'static>> {
    if header.is_empty() {
        return Vec::new();
    }
    // The parser uses the line ending to finish a bare address.
    MessageStream::new(format!("{header}\n").as_bytes())
        .parse_address()
        .into_address()
        .map(|list| list.into_owned().into_list())
        .unwrap_or_default()
}

fn name(s: &State, person: &Addr, short: bool) -> String {
    let address = person.address().unwrap_or_default().trim();
    if !address.is_empty()
        && (address.eq_ignore_ascii_case(s.email())
            || s.mail
                .aliases
                .iter()
                .any(|a| a.eq_ignore_ascii_case(address)))
    {
        return "Me".into();
    }
    let Some(full) = person
        .name()
        .filter(|n| !n.is_empty() && !n.contains('@'))
        .or_else(|| known_sender(s, address))
    else {
        return address.into();
    };
    if short {
        let given = full.split_once(',').map_or(full, |(_, given)| given);
        return given.split_whitespace().next().unwrap_or(full).into();
    }
    full.into()
}

fn summary(s: &State, m: &Letter, open: bool) -> String {
    let mut title = if m.sent || m.draft {
        "Me".to_owned()
    } else {
        people(&m.from)
            .first()
            .map(|p| name(s, p, false))
            .filter(|n| !n.is_empty())
            .unwrap_or_else(|| m.sender().to_owned())
    };
    if !open {
        return title;
    }
    let mut seen = std::collections::HashSet::new();
    let mut recipients = Vec::new();
    for person in people(&m.to).into_iter().chain(people(&m.cc)) {
        let Some(address) = person.address() else {
            continue;
        };
        if seen.insert(address.to_lowercase()) && recipients.len() < 3 {
            recipients.push(name(s, &person, true));
        }
    }
    if seen.len() > 3 {
        recipients.push(format!("{} more", seen.len() - 3));
    }
    if let Some((last, rest)) = recipients.split_last() {
        title.push_str(" to ");
        if !rest.is_empty() {
            title.push_str(&rest.join(", "));
            title.push_str(" & ");
        }
        title.push_str(last);
    }
    title
}

fn carets(l: Layout, index: usize, detailed: bool) -> El {
    let (top, bottom) = if detailed { (&DOWN, &UP) } else { (&UP, &DOWN) };
    let pair = el()
        .key(format!("header-carets-{index}"))
        .size(13., 20.)
        .child(icon(top, 13.).color(l.p.soft).absolute(0., 0.))
        .child(icon(bottom, 13.).color(l.p.soft).absolute(0., 7.));
    if l.touch || detailed {
        pair
    } else {
        pair.group_opacity(0., 1.)
    }
}

fn toggle(index: usize, label: String) -> El {
    row()
        .key(format!("message-{index}"))
        .role("button")
        .label(label)
        .focusable(true)
        .center_y()
        .gap(13.)
        .on_press(move |s: &mut State| s.toggle_header(index))
}

fn addresses(value: &str, p: Palette) -> El {
    let mut names = String::new();
    let mut spans = Vec::new();
    for person in people(value) {
        if !names.is_empty() {
            names.push_str(", ");
        }
        if let Some(name) = person
            .name()
            .filter(|n| !n.is_empty() && Some(*n) != person.address())
        {
            names.push_str(name);
            if let Some(address) = person.address() {
                let start = names.len();
                names.push_str(&format!(" <{address}>"));
                spans.push(rune::Span::new(start, names.len()).color(p.muted));
            }
        } else if let Some(address) = person.address() {
            names.push_str(address);
        }
    }
    if names.is_empty() {
        names.push_str(value);
    }
    text(names)
        .font(ui_font(14., REGULAR).lh(24.))
        .color(p.ink)
        .spans(spans)
        .wrap_anywhere()
        .selectable(true)
        .w(0.)
        .grow(1.)
}

fn details(l: Layout, m: &Letter, index: usize) -> El {
    let p = l.p;
    let mut rows = col().key(format!("header-details-{index}")).w_full().pt(2.);
    for (field, value) in [
        ("From", &m.from),
        ("To", &m.to),
        ("Cc", &m.cc),
        ("Bcc", &m.bcc),
        ("Reply-To", &m.reply_to),
    ] {
        if value.trim().is_empty() || (field == "Reply-To" && value == &m.from) {
            continue;
        }
        rows = rows.child(
            row()
                .w_full()
                .child(
                    text(field)
                        .font(ui_font(14., REGULAR).lh(24.))
                        .color(p.muted)
                        .w(60.),
                )
                .child(addresses(value, p)),
        );
    }
    let timestamp = DateTime::from_timestamp(m.date, 0)
        .map(|utc| {
            let local = utc.with_timezone(&Local);
            let day = local.format("%A, %B %-d %Y");
            let time = format!("at {} {}", local.format("%-I:%M %p"), zone_label(local));
            format!("{day} {}", time.replace(' ', "\u{a0}"))
        })
        .unwrap_or_default();
    rows.child(
        toggle(index, format!("Hide message details, {timestamp}"))
            .w_full()
            .child(
                text(timestamp)
                    .font(ui_font(14., REGULAR).lh(24.))
                    .color(p.muted)
                    .wrap()
                    .shrink()
                    .min_w(0.),
            )
            .child(carets(l, index, true)),
    )
}

pub(super) fn render(s: &State, l: Layout, m: &Letter, index: usize) -> El {
    let p = l.p;
    let open = s.expanded.contains(&index);
    if open && s.detailed_headers.contains(&index) {
        return details(l, m, index);
    }
    let mobile = native_reader(s);
    let title = summary(s, m, !mobile && open && m.invitations.is_empty());
    let date = label(
        date(m.date),
        if mobile { 13. } else { 12. },
        REGULAR,
        p.muted,
    );
    let heading = row()
        .w_full()
        .center_y()
        .gap(if mobile { 6. } else { 12. })
        .h(if mobile {
            44.
        } else if l.touch {
            36.
        } else {
            26.
        });
    if !open {
        let quoted = history::plain_range(&m.body, index > 0 || !m.in_reply_to.is_empty());
        let summary = m
            .body
            .split('\n')
            .enumerate()
            .filter(|(n, _)| !quoted.as_ref().is_some_and(|r| r.contains(n)))
            .flat_map(|(_, line)| line.split_whitespace())
            .take(64)
            .collect::<Vec<_>>()
            .join(" ");
        return heading
            .key(format!("message-{index}"))
            .role("button")
            .label(format!("Expand message from {title}"))
            .focusable(true)
            .on_press(move |s: &mut State| {
                s.message = index;
                s.expanded.insert(index);
            })
            .child(line(title, 14., MEDIUM, p.ink).max_w(l.main * 0.35))
            .child(preview(summary, 13., p.muted).w(0.).grow(1.))
            .child(date);
    }
    let sender = toggle(index, format!("Show message details, {title}"))
        .w(0.)
        .grow(1.)
        .h_full()
        .child(line(title, if mobile { 15. } else { 14. }, MEDIUM, p.ink));
    let mut heading = if mobile {
        heading.child(sender)
    } else {
        heading
            .hover_group()
            .group_motion(rune::Spring::NONE, rune::Spring::NONE)
            .hover_motion(rune::Spring::NONE, rune::Spring::NONE)
            .child(sender.child(carets(l, index, false)))
    };
    #[cfg(target_os = "ios")]
    if mobile {
        let dot = || el().size(3., 3.).radius(1.5).fill(p.ink);
        heading = heading.child(
            button(&format!("message-more-{index}"), "Message actions", p)
                .size(44., 44.)
                .gap(2.5)
                .child(dot())
                .child(dot())
                .child(dot())
                .on_press(move |s: &mut State| {
                    s.ios.message_menu = s
                        .current()
                        .and_then(|t| t.messages.get(index))
                        .map(|m| m.id.clone());
                }),
        );
    }
    if !mobile && !l.phone && s.screen == Screen::Reader {
        let mut actions = row().key(format!("header-actions-{index}"));
        for (kind, title, symbol) in [
            ("reply", "Reply", &BACK_UP),
            ("all", "Reply All", &BACK_UP_DOUBLE),
            ("forward", "Forward", &FORWARD_UP),
        ] {
            actions = actions.child(
                button(&format!("message-{index}-{kind}"), title, p)
                    .help(title)
                    .size(30., if l.touch { 36. } else { 26. })
                    .child(icon(symbol, 18.).color(p.soft))
                    .on_press(move |s: &mut State| s.compose_for(kind, Some(index))),
            );
        }
        heading = heading.child(if l.touch {
            actions
        } else {
            actions.group_opacity(0., 1.)
        });
    }
    heading.child(
        row()
            .key(format!("collapse-message-{index}"))
            .role("button")
            .label("Collapse message")
            .help("Collapse message")
            .center_y()
            .h_full()
            .child(date)
            .focusable(true)
            .on_press(move |s: &mut State| {
                s.message = index;
                s.expanded.remove(&index);
            }),
    )
}
