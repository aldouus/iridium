use super::*;
use crate::favicons::IconTone;
use iridium_types::Change;

fn header(s: &State, l: Layout) -> El {
    let p = l.p;
    let mut bar = row()
        .key("header")
        .w_full()
        .h(if l.phone { 54. } else { 72. })
        .px(if l.phone { 8. } else { 15. })
        .center_y()
        .gap(if l.phone { 4. } else { 10. })
        .child(drawer::trigger(l));
    if !s.selected.is_empty() {
        bar = bar
            .child(label(
                format!("{} selected", s.selected.len()),
                14.,
                MEDIUM,
                p.ink,
            ))
            .child(spacer());
        for (name, g, cmd) in [
            ("Done", &CHECK, Command::Act(Action::Done)),
            ("Star", &STAR, Command::Act(Action::Star)),
            ("Trash", &BIN, Command::Act(Action::Trash)),
            ("More", &BOLT, Command::Show(Panel::Commands)),
        ] {
            bar = bar.child(glyph(&format!("bulk-{name}"), name, g, p, cmd))
        }
        return bar.child(
            button("clear", "Clear selection", p)
                .size(30., 30.)
                .child(icon(&CLOSE, 16.).color(p.muted))
                .on_press(State::clear_selection),
        );
    }
    if matches!(s.folder, Folder::Important | Folder::Other) {
        if !l.phone
            && l.main > 820.
            && !s.mail.hide_calendar_split
            && s.split_visible(crate::splits::CALENDAR_QUERY)
        {
            let count = s
                .mail
                .threads
                .iter()
                .filter(|t| t.matches_search(crate::splits::CALENDAR_QUERY))
                .count();
            bar = bar.child(tab(
                "calendar-tab",
                "Calendar",
                count,
                false,
                l,
                Command::CalendarSplit,
            ));
        }
        for f in [Folder::Important, Folder::Other] {
            let count = s
                .mail
                .threads
                .iter()
                .filter(|t| s.mail.belongs(t, f))
                .count();
            if s.mail.hide_empty && count == 0 && s.folder != f {
                continue;
            }
            bar = bar.child(tab(
                &format!("tab-{}", f.name()),
                f.name(),
                count,
                s.folder == f,
                l,
                Command::Go(f),
            ))
        }
        if !l.phone {
            let capacity = ((l.main - 560.) / 112.).floor().max(1.) as usize;
            for (i, q) in s
                .mail
                .splits
                .iter()
                .enumerate()
                .filter(|(_, q)| s.split_visible(q))
                .take(capacity)
            {
                let query = q.clone();
                let name = s.split_name(q);
                bar = bar.child(
                    button(&format!("split-{i}"), name, p)
                        .max_w(110.)
                        .h(32.)
                        .child(line(name, 14., REGULAR, p.muted))
                        .on_press(move |s: &mut State| s.search(query.clone())),
                )
            }
        }
    } else {
        bar = bar
            .child(glyph(
                "inbox",
                "Back to Inbox",
                &BACK,
                p,
                Command::Go(Folder::Important),
            ))
            .child(line(
                if s.folder == Folder::Search {
                    if s.mail.splits.contains(&s.query) || s.query == crate::splits::CALENDAR_QUERY
                    {
                        s.split_name(&s.query).to_owned()
                    } else {
                        format!("Search   {}", s.query)
                    }
                } else {
                    s.folder.name().into()
                },
                17.,
                MEDIUM,
                p.ink,
            ));
        if s.folder == Folder::Search && s.mail.splits.contains(&s.query) {
            bar = bar.child(
                button("remove-split", "Remove split", p)
                    .size(32., 32.)
                    .child(icon(&CLOSE, 15.).color(p.muted))
                    .on_press(|s: &mut State| {
                        s.set_split(&s.query.clone(), false);
                        s.toast("Split removed");
                    }),
            );
        }
    }
    if matches!(s.folder, Folder::Important | Folder::Other)
        || (s.folder == Folder::Search && s.split_active(&s.query))
    {
        let gear = glyph(
            "split-settings",
            "Split Inbox Settings",
            &GEAR,
            p,
            Command::Show(Panel::SplitSettings),
        )
        .size(if l.touch { 38. } else { 30. }, 38.);
        bar = bar
            .hover_group()
            .group_motion(rune::Spring::NONE, rune::Spring::NONE)
            .hover_motion(rune::Spring::NONE, rune::Spring::NONE)
            .child(if l.touch {
                gear
            } else {
                gear.group_opacity(0., 1.)
            });
    }
    bar = bar.child(spacer());
    if s.filter != Filter::All {
        bar = bar
            .child(link("filter", s.filter.name(), p, Command::Filter(s.filter)).fill(p.selected))
    }
    if !l.phone {
        if l.aside == 0. && l.w >= 1030. {
            bar = bar.child(glyph(
                "show-side",
                "Show side panel",
                &PANEL,
                p,
                Command::Side,
            ))
        }
        bar = bar.child(glyph(
            "compose",
            "Compose",
            &COMPOSE,
            p,
            Command::Compose("new"),
        ));
    }
    bar.child(
        glyph("search", "Search", &SEARCH, p, Command::Show(Panel::Search))
            .size(if l.phone { 40. } else { 30. }, 40.),
    )
}
fn tab(key: &str, title: &str, count: usize, active: bool, l: Layout, cmd: Command) -> El {
    let p = l.p;
    let c = if active { p.ink } else { p.muted };
    button(key, title, p)
        .gap(5.)
        .h(41.)
        .px(if l.phone { 5. } else { 8. })
        .shrink()
        .min_w(0.)
        .child(line(
            title,
            if l.phone { 15. } else { 16. },
            if active { MEDIUM } else { REGULAR },
            c,
        ))
        .child(label(count.to_string(), 11., REGULAR, p.muted))
        .on_press(move |s: &mut State, tx: &mut Tx| s.run(cmd, tx))
}

fn date_group(at: i64) -> &'static str {
    let days = (now() - at) / 86400;
    if days >= 7 && stamp(at, "%Y-%m") != stamp(now(), "%Y-%m") {
        "Older"
    } else if days >= 7 {
        "Earlier this month"
    } else if days >= 1 {
        "Last 7 days"
    } else {
        ""
    }
}

pub fn list(s: &State, l: Layout) -> El {
    let p = l.p;
    let mut shell = col().child(header(s, l));
    let list_key = format!("mail-list-{}", s.folder.name());
    let mut body = scroll(&list_key).px(if l.phone { 4. } else { 6. });
    let rows = std::rc::Rc::new(s.rows());
    if s.cursor > 0
        && let Some(&index) = rows.get(s.cursor)
    {
        let row_key = format!("conversation-{}", s.mail.threads[index].id);
        body = body.on_mount(move |_: &mut State, tx: &mut Tx| {
            tx.scroll_center_unless_visible_in_instant(list_key.clone(), row_key.clone());
        });
    }
    let mut count = rows.len();
    if s.folder == Folder::Drafts {
        for job in s
            .mail
            .features
            .jobs
            .iter()
            .filter(|j| j.kind == "send" && j.state == "restored")
        {
            count += 1;
            let j = job.clone();
            body = body.child(
                button(&format!("restored-{}", j.id), "Restored draft", l.p)
                    .w_full()
                    .child(
                        detail(
                            "Restored draft",
                            "Scheduled send stopped",
                            &stamp(j.updated, "%b %-d, %-I:%M %p"),
                            l,
                        )
                        .grow(1.),
                    )
                    .on_press(move |s: &mut State| s.preview_schedule(j.clone())),
            );
        }
    }
    if s.folder == Folder::Drafts && !s.mail.local_drafts.is_empty() {
        count += s.mail.local_drafts.len();
        shell = shell.child(
            link(
                "local-drafts",
                &format!("On this device  ·  {}", s.mail.local_drafts.len()),
                p,
                Command::Show(Panel::LocalDrafts),
            )
            .fill(p.selected),
        );
    }
    if !rows.is_empty() {
        let keys = rows.clone();
        body = body.child(
            col()
                .key("conversations")
                .w_full()
                .growth(rune::GrowthSpec::default())
                .virtual_rows(
                    rows.len(),
                    if l.phone { 82. } else { 35. },
                    move |s: &State, i| {
                        format!("conversation-{}", s.mail.threads[keys[i]].id).into()
                    },
                    move |s: &State, i| {
                        let t = &s.mail.threads[rows[i]];
                        let mut item = col().w_full();
                        let group = date_group(t.activity());
                        if !group.is_empty()
                            && (i == 0
                                || group != date_group(s.mail.threads[rows[i - 1]].activity()))
                        {
                            item = item.child(
                                row()
                                    .h(43.)
                                    .px(if l.phone { 18. } else { 56. })
                                    .center_y()
                                    .child(label(group, 12., REGULAR, p.muted)),
                            );
                        }
                        item.child(thread(s, l, &rows, i, group))
                    },
                ),
        );
    }
    if !s.page.is_empty() {
        body = body.child(
            button("load-more", "Load more", p)
                .h(50.)
                .w_full()
                .child(label("Load more", 13., MEDIUM, p.muted))
                .on_press(|s: &mut State| s.request_folder()),
        );
    }
    match s.folder {
        Folder::Chat => {
            for (name, preview) in &s.mail.chats {
                count += 1;
                body = body.child(detail(name, preview, "", l));
            }
        }
        Folder::Opens => {
            for hit in &s.mail.features.opens {
                count += 1;
                let target = hit.clone();
                body = body.child(
                    detail(
                        &hit.recipient,
                        if hit.clicked {
                            "Link clicked"
                        } else {
                            "Message opened"
                        },
                        &age(hit.at),
                        l,
                    )
                    .on_press(move |s: &mut State| s.open_hit(&target)),
                );
            }
        }
        Folder::Outbox => {
            for j in s
                .mail
                .features
                .jobs
                .iter()
                .filter(|j| (j.kind == "send" && j.state != "restored") || j.kind == "draft")
            {
                count += 1;
                let title = s
                    .mail
                    .threads
                    .iter()
                    .find(|t| t.id == j.thread)
                    .map(|t| t.last().subject.as_str())
                    .unwrap_or(if j.kind == "draft" {
                        "Auto Draft"
                    } else {
                        "Scheduled message"
                    });
                let id = j.id.clone();
                if j.kind == "send" && j.state == "pending" && j.mode == "editable" {
                    let job = j.clone();
                    let hint = if j.cancel_on_reply {
                        "If no reply"
                    } else {
                        "Regardless"
                    };
                    body = body.child(
                        button(&format!("scheduled-{id}"), title, p)
                            .w_full()
                            .child(
                                detail(title, hint, &stamp(j.due, "%b %-d, %-I:%M %p"), l)
                                    .grow(1.)
                                    .shrink(),
                            )
                            .on_press(move |s: &mut State| s.preview_schedule(job.clone())),
                    );
                    continue;
                }
                let mut info = row().center_y().w_full().child(
                    detail(title, &j.state, &stamp(j.due, "%b %-d, %-I:%M %p"), l)
                        .grow(1.)
                        .shrink(),
                );
                if j.state != "running" {
                    info = info.child(
                        button(&format!("cancel-{id}"), "Remove", p)
                            .size(42., 42.)
                            .child(icon(&CLOSE, 16.).color(p.muted))
                            .on_press(move |s: &mut State| {
                                s.service(Change::Cancel { id: id.clone() })
                            }),
                    );
                }
                body = body.child(info)
            }
        }
        _ => (),
    }
    if !s.mail.failed.is_empty() {
        shell = shell.child(
            link(
                "review-failed",
                "Review failed delivery",
                p,
                Command::Recover,
            )
            .fill(p.selected),
        )
    }
    if count == 0 {
        let title = if s.net.loading || s.net.busy {
            "Loading…"
        } else if s.folder == Folder::Search {
            "No matching conversations"
        } else if s.folder == Folder::Important || s.folder == Folder::Other {
            "Inbox Zero"
        } else {
            "Nothing here yet"
        };
        body = body.child(
            col()
                .h((l.h * 0.62).max(180.))
                .w_full()
                .center()
                .gap(14.)
                .child(icon(&MAIL, 32.).color(p.soft))
                .child(label(title, 19., REGULAR, p.ink))
                .child(link(
                    "return-inbox",
                    "Back to Inbox",
                    p,
                    Command::Go(Folder::Important),
                )),
        );
    }
    if !s.net.error.is_empty() && l.aside == 0. {
        shell = shell.child(line(&s.net.error, 12., REGULAR, p.muted).px(14.).h(24.))
    }
    shell.child(body)
}

fn detail(title: &str, preview: &str, date: &str, l: Layout) -> El {
    let p = l.p;
    row()
        .center_y()
        .gap(12.)
        .h(70.)
        .px(18.)
        .hover_fill(p.hover)
        .child(
            col()
                .w(0.)
                .grow(1.)
                .gap(5.)
                .child(line(title, 14., MEDIUM, p.ink))
                .child(line(preview, 13., REGULAR, p.muted)),
        )
        .child(label(date, 11., REGULAR, p.soft))
}

fn favicon(s: &State, l: Layout, m: &Letter, i: usize) -> El {
    let address = if m.sent || m.draft {
        [&m.to, &m.cc, &m.bcc]
            .into_iter()
            .find(|v| !v.trim().is_empty())
            .map_or("", String::as_str)
    } else {
        &m.from
    };
    let size = if l.phone { 18. } else { 16. };
    let slot = el().size(size, size).center();
    if let Some((image, tone)) = s.favicon(address) {
        let slot = slot.key(format!("favicon-{i}"));
        let (slot, side) = match (tone, l.p.dark) {
            (IconTone::Dark, true) => (slot.radius(4.).fill(gray(224)), size - 2.),
            (IconTone::Light, false) => (slot.radius(4.).fill(gray(134)), size - 2.),
            _ => (slot.clip_rounded(3.), size),
        };
        return slot.child(
            el().size(side, side)
                .pixels_fit(image.pixels(), rune::SurfaceFit::Fit),
        );
    }
    let initial = address
        .chars()
        .find(|c| c.is_alphanumeric())
        .and_then(|c| c.to_uppercase().next());
    slot.key(format!("favicon-placeholder-{i}"))
        .radius(4.)
        .fill(l.p.ink.alpha(if l.p.dark { 0.13 } else { 0.065 }))
        .child(match initial {
            Some(c) => label(c.to_string(), size * 0.64, REGULAR, l.p.muted),
            None => icon(&MAIL, size - 5.).color(l.p.muted),
        })
}

fn thread(s: &State, l: Layout, rows: &[usize], i: usize, group: &str) -> El {
    let p = l.p;
    let t = &s.mail.threads[rows[i]];
    let m = t.last();
    let active = s.cursor == i;
    let selected = s.selected.contains(&t.id);
    // Only join rows that touch in this view. A date heading breaks the highlight.
    let joins = |index: usize| {
        let other = &s.mail.threads[rows[index]];
        selected && s.selected.contains(&other.id) && date_group(other.activity()) == group
    };
    let top = if i > 0 && joins(i - 1) { 0. } else { 4. };
    let bottom = if i + 1 < rows.len() && joins(i + 1) {
        0.
    } else {
        4.
    };
    let unread = t.has("UNREAD");
    let sender = if m.draft {
        format!("Draft to {}", m.to)
    } else if m.sent {
        format!("To: {}", m.to)
    } else {
        m.sender().to_owned()
    };
    let subject = if m.subject.is_empty() {
        "(no subject)"
    } else {
        &m.subject
    };
    let mut r = row()
        .key(format!("row-{i}"))
        .role("button")
        .label(format!("{sender}, {subject}"))
        .a11y_selected(selected)
        .focusable(true)
        .h(if l.phone { 82. } else { 35. })
        .w_full()
        .center_y()
        .corners([top, top, bottom, bottom])
        .hover_group()
        .group_motion(rune::Spring::NONE, rune::Spring::NONE)
        .hover_motion(rune::Spring::NONE, rune::Spring::NONE)
        .hover_fill(if selected { p.selected } else { p.hover })
        .on_press(move |s: &mut State, tx: &mut Tx| {
            if s.selected.is_empty() && !tx.mods().shift {
                s.open(i)
            } else {
                s.select(i, tx.mods().shift)
            }
        });
    if l.aside > 0. && !l.touch && s.settings_cursor.is_none() && s.screen == Screen::List {
        let id = t.id.clone();
        r = r.on_hover_change(move |s: &mut State, over, tx| {
            if over && s.sidebar_thread.as_ref() != Some(&id) {
                s.sidebar_thread = Some(id.clone());
                tx.scroll_to_y("context-content", 0.);
            }
        });
    }
    if selected || (active && s.selected.is_empty()) {
        r = r.fill(p.selected)
    }
    // The focus bar is narrower than the corner radius. Clip it to the row's left edge.
    if active && (top > 0. || bottom > 0.) {
        r = r.clip_corners([top, 0., 0., bottom]);
    }
    r = r.child(
        el().w(if l.phone { 3. } else { 4. })
            .h_full()
            .fill(if active { p.ink } else { p.bg.alpha(0.) }),
    );
    // Let the checkbox follow the row's hover group across its full width.
    let select = row()
        .key(format!("select-{i}"))
        .role("checkbox")
        .focusable(true)
        .center()
        .label(format!("Select {sender}, {subject}"))
        .checked(selected)
        .help("Select conversation. Shift-click to select a range.")
        .h_full()
        .w(if l.phone { 26. } else { 37. })
        .on_press(move |s: &mut State, tx: &mut Tx| s.select(i, tx.mods().shift));
    let status = if t.reminded_at > 0 && t.reminded_at >= m.date && t.has("INBOX") {
        Some(icon(&CLOCK, 14.).label("Reminder returned").color(p.muted))
    } else if t.has("STARRED") {
        Some(icon(&STAR, 14.).color(p.ink))
    } else {
        None
    };
    let marker = el()
        .key(format!("checkbox-{i}"))
        .size(14., 14.)
        .radius(3.)
        .center();
    let marker = if selected {
        marker.fill(p.ink).child(icon(&CHECK, 13.).color(p.bg))
    } else if !s.selected.is_empty() {
        marker.border(1., p.soft)
    } else if let Some(status) = status {
        if l.touch {
            status
        } else {
            marker
                .border(1., p.soft.alpha(0.))
                .group_border(p.soft)
                .child(status.key(format!("status-{i}")).group_opacity(1., 0.))
        }
    } else if active || l.touch {
        marker.border(1., p.soft)
    } else {
        marker.border(1., p.soft.alpha(0.)).group_border(p.soft)
    };
    let weight = if unread { MEDIUM } else { REGULAR };
    let has_files = t.messages.iter().any(|m| !m.files.is_empty());
    let clip = || {
        icon(&CLIP, 14.)
            .key(format!("paperclip-{i}"))
            .label("Has attachments")
            .color(p.soft)
    };
    r = r.child(select.child(marker)).child(
        el().w(if l.phone { 9. } else { 15. }).center().child(
            el().size(5.5, 5.5)
                .radius(3.)
                .fill(if unread { p.unread } else { p.bg.alpha(0.) }),
        ),
    );
    if l.phone {
        let mut heading = row()
            .w_full()
            .center_y()
            .gap(7.)
            .child(favicon(s, l, m, i))
            .child(line(sender, 15., weight, p.ink).w(0.).grow(1.));
        if has_files {
            heading = heading.child(clip());
        }
        return r
            .child(
                col()
                    .w(0.)
                    .grow(1.)
                    .gap(4.)
                    .px(4.)
                    .child(heading.child(label(date(t.activity()), 11., REGULAR, p.muted)))
                    .child(line(subject, 14., REGULAR, p.ink))
                    .child(preview(&t.snippet, 13., p.muted)),
            )
            .child(el().w(10.));
    }
    let sender_width = (l.main * 0.205).clamp(122., 245.);
    r = r.child(
        row()
            .w(sender_width)
            .center_y()
            .gap(7.)
            .child(favicon(s, l, m, i))
            .child(line(sender, 12.5, weight, p.ink).w(0.).grow(1.))
            .child(el().w(5.)),
    );
    if let Some(tag) = t.custom().next() {
        r = r
            .child(
                el().h(17.)
                    .max_w(78.)
                    .px(4.)
                    .radius(3.)
                    .center()
                    .fill(p.rule)
                    .child(line(tag, 10., REGULAR, p.ink)),
            )
            .child(el().w(6.));
    }
    r = r
        .child(line(subject, 12.5, REGULAR, p.ink).max_w(l.main * 0.36))
        .child(el().w(13.))
        .child(
            preview(
                t.snippet.split_whitespace().collect::<Vec<_>>().join(" "),
                12.5,
                p.muted,
            )
            .w(0.)
            .grow(1.),
        );
    if has_files {
        r = r.child(clip());
    }
    if active && s.selected.is_empty() {
        r = r
            .child(glyph(
                "done",
                "Mark Done",
                &ARCHIVE,
                p,
                Command::Act(Action::Done),
            ))
            .child(glyph(
                "remind",
                "Remind me",
                &CLOCK,
                p,
                Command::Show(Panel::Remind),
            ))
            .child(glyph(
                "more",
                "Commands",
                &BOLT,
                p,
                Command::Show(Panel::Commands),
            ));
    } else {
        r = r.child(
            row()
                .w(85.)
                .center_y()
                .child(spacer())
                .child(label(date(t.activity()), 11.5, REGULAR, p.muted))
                .child(el().w(16.)),
        );
    }
    r.child(el().w(8.))
}
