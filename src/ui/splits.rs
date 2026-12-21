use super::*;
use crate::splits::{CALENDAR_QUERY, CATEGORIES, Preset};
mod editor;

pub fn overlay(s: &State, l: Layout) -> El {
    let gallery = s.panel == Panel::Library;
    let (title, max_width, max_height) = if gallery {
        ("Split Inbox Library", 1080., 980.)
    } else if s.panel == Panel::Split {
        if let Some(preset) = s.split_form.preset() {
            (preset.name, 550., 410.)
        } else {
            (
                if s.split_form.original.is_empty() {
                    "New Split Inbox"
                } else {
                    "Edit Split Inbox"
                },
                550.,
                if l.phone { 620. } else { 545. },
            )
        }
    } else {
        ("Split Inbox Settings", 550., 490.)
    };
    let w = (l.w - 24.).min(max_width);
    let h = (l.h - 32.).min(max_height);
    let p = l.p;
    let dialog = col()
        .key(format!("dialog-{:?}", s.panel))
        .role("dialog")
        .label(title)
        .clip_rounded(12.)
        .size(w, h)
        .radius(12.)
        .fill(p.bg)
        .border(1., p.rule)
        .modal_tx(true, |s: &mut State, _| s.back())
        .child(if gallery {
            library(s, l, w)
        } else if s.panel == Panel::Split {
            editor::view(s, l, w, h, title)
        } else {
            settings(s, l, w)
        });
    el().key("overlay")
        .absolute(0., 0.)
        .size(l.w, l.h)
        .center()
        .fill(gray(0).alpha(0.46))
        .child(dialog)
}

fn primary(key: &str, title: &str, p: Palette, panel: Panel) -> El {
    button(key, title, p)
        .px(15.)
        .h(34.)
        .radius(8.)
        .fill(p.ink)
        .hover_fill(p.muted)
        .child(label(title, 14., REGULAR, p.bg))
        .on_press(move |s: &mut State| s.show(panel))
}

fn settings(s: &State, l: Layout, w: f32) -> El {
    let p = l.p;
    let narrow = w < 485.;
    let mut content = col()
        .w_full()
        .h_full()
        .px(if narrow { 16. } else { 31. })
        .py(14.)
        .child(
            row()
                .w_full()
                .center_y()
                .h(38.)
                .child(label("Split Inbox Settings", 16., REGULAR, p.ink))
                .child(spacer())
                .child(glyph("close", "Close settings", &CLOSE, p, Command::Back)),
        );
    let intro = label(
        "Choose which splits appear in your inbox, or explore the library to add a new one.",
        12.5,
        REGULAR,
        p.muted,
    )
    .wrap();
    let add = primary("add-split", "Add Split Inbox", p, Panel::Library);
    let hide = if s.mail.hide_empty {
        "Show empty splits"
    } else {
        "Hide empty splits"
    };
    let toggle = || {
        button("hide-empty-splits", hide, p)
            .h(30.)
            .child(label(hide, 12., REGULAR, p.muted))
            .on_press(|s: &mut State| {
                s.mail.hide_empty = !s.mail.hide_empty;
                s.dirty();
            })
    };
    if narrow {
        content = content.child(
            row()
                .w_full()
                .h(55.)
                .center_y()
                .child(add)
                .child(spacer())
                .child(toggle()),
        );
    } else {
        content = content.child(
            row()
                .w_full()
                .h(68.)
                .gap(18.)
                .center_y()
                .child(intro.w(0.).grow(1.))
                .child(add),
        );
    }
    let mut tabs = row().h(34.).w_full().gap(22.).center_y();
    for (inactive, title) in [(false, "Active"), (true, "Inactive")] {
        let selected = s.split_inactive == inactive;
        tabs = tabs.child(
            col()
                .h(34.)
                .child(
                    button(&format!("splits-{title}"), title, p)
                        .h(32.)
                        .child(label(
                            title,
                            12.5,
                            REGULAR,
                            if selected { p.ink } else { p.muted },
                        ))
                        .on_press(move |s: &mut State| s.split_inactive = inactive),
                )
                .child(
                    el().w_full()
                        .h(2.)
                        .fill(if selected { p.ink } else { p.bg }),
                ),
        );
    }
    if !narrow {
        tabs = tabs.child(spacer()).child(toggle());
    }
    content = content.child(tabs).child(rule(p));
    let inactive = s.split_inactive;
    let mut list = scroll(if inactive {
        "inactive-splits"
    } else {
        "active-splits"
    })
    .py(12.)
    .gap(4.);
    let entry = |title: &str, info: &str| {
        col()
            .w(0.)
            .grow(1.)
            .gap(4.)
            .child(line(title, 12.5, MEDIUM, p.ink))
            .child(line(info, 12., REGULAR, p.muted))
    };
    let open = |f: Folder, info: &str| {
        button(&format!("split-open-{}", f.name()), f.name(), p)
            .h(49.)
            .w_full()
            .child(entry(f.name(), info))
            .on_press(move |s: &mut State| s.choose(f))
    };
    if !inactive {
        list = list.child(open(
            Folder::Important,
            "Personal and high-priority conversations.",
        ));
    }
    let action = if inactive { "Activate" } else { "Deactivate" };
    if s.mail.hide_calendar_split == inactive {
        list = list.child(
            row()
                .w_full()
                .center_y()
                .gap(6.)
                .child(
                    button("split-calendar", "Calendar", p)
                        .h(49.)
                        .child(entry(
                            "Calendar",
                            "Calendar invitations and meeting updates.",
                        ))
                        .on_press(|s: &mut State| s.edit_split(CALENDAR_QUERY))
                        .w(0.)
                        .grow(1.),
                )
                .child(
                    button("calendar-open", "Open Calendar split", p)
                        .size(26., 32.)
                        .child(icon(&RIGHT, 14.).color(p.muted))
                        .on_press(|s: &mut State| s.search(CALENDAR_QUERY.into())),
                )
                .child(
                    button("toggle-calendar", action, p)
                        .px(5.)
                        .h(32.)
                        .child(label(action, 12., REGULAR, p.muted))
                        .on_press(|s: &mut State| {
                            s.mail.hide_calendar_split = !s.mail.hide_calendar_split;
                            s.dirty();
                        }),
                ),
        );
    }
    let queries = if inactive {
        &s.mail.inactive_splits
    } else {
        &s.mail.splits
    };
    for (i, q) in queries.iter().enumerate() {
        let query = q.clone();
        let target = q.clone();
        let edit = q.clone();
        let title = s.split_name(q);
        list = list.child(
            row()
                .w_full()
                .center_y()
                .gap(6.)
                .child(
                    button(&format!("split-edit-{i}"), title, p)
                        .w(0.)
                        .grow(1.)
                        .h(49.)
                        .child(entry(
                            title,
                            if title == q { "Custom Gmail search" } else { q },
                        ))
                        .on_press(move |s: &mut State| s.edit_split(&edit)),
                )
                .child(
                    button(&format!("split-open-{i}"), "Open split", p)
                        .size(26., 32.)
                        .child(icon(&RIGHT, 14.).color(p.muted))
                        .on_press(move |s: &mut State| s.search(target.clone())),
                )
                .child(
                    button(&format!("split-toggle-{i}"), action, p)
                        .px(5.)
                        .h(32.)
                        .child(label(action, 12., REGULAR, p.muted))
                        .on_press(move |s: &mut State| s.set_split(&query, inactive)),
                ),
        );
    }
    if !inactive {
        list = list.child(open(
            Folder::Other,
            "Newsletters, social updates and automated messages.",
        ));
    } else if queries.is_empty() && !s.mail.hide_calendar_split {
        list = list.child(label("No inactive splits", 13., REGULAR, p.muted).h(42.));
    }
    content
        .child(list)
        .child(rule(p))
        .child(row().h(41.).center_y().child(line(
            "Use Tab and Shift Tab to move between inboxes.",
            12.,
            REGULAR,
            p.muted,
        )))
}

fn library(s: &State, l: Layout, w: f32) -> El {
    let p = l.p;
    let pad = if w < 650. { 16. } else { 32. };
    let sidebar = w >= 780.;
    let width = w - 2. * pad - if sidebar { 204. } else { 0. } - 2.;
    let mut layout = row().w_full().h_full().padding(pad).gap(24.);
    if sidebar {
        let mut categories = col()
            .key("split-categories")
            .scroll(ScrollSpec {
                stick_bottom: false,
            })
            .w(180.)
            .h_full()
            .child(label("Category", 12.5, MEDIUM, p.muted).px(12.).h(36.));
        for (i, category) in CATEGORIES.iter().enumerate() {
            let selected = i == s.split_category && s.input.text.is_empty();
            categories = categories.child(
                button(&format!("category-{i}"), category, p)
                    .w_full()
                    .h(33.)
                    .px(12.)
                    .fill(if selected { p.selected } else { p.bg })
                    .child(line(*category, 12.5, MEDIUM, p.ink))
                    .child(spacer())
                    .on_press(move |s: &mut State| {
                        s.split_category = i;
                        s.menu = 0;
                        s.input = TextEdit::new("");
                        s.split_search = false;
                    }),
            );
        }
        layout = layout.child(categories)
    }
    let mut head = row().w_full().h(38.).center_y().gap(6.);
    if s.split_search {
        head = head.child(
            text_input(&s.input, ui_font(14., REGULAR))
                .key("preset-search")
                .label("Search presets")
                .autofocus()
                .single_line()
                .placeholder("Search all presets", p.soft)
                .color(p.ink)
                .w(0.)
                .grow(1.)
                .h(34.)
                .on_edit(|s: &mut State| &mut s.input)
                .on_input_change(|s: &mut State, _| s.menu = 0),
        );
    } else {
        head = head
            .child(line("Split Inbox Library", 16., REGULAR, p.ink))
            .child(spacer());
    }
    head = head
        .child(
            button("library-search", "Search presets", p)
                .size(30., 30.)
                .child(icon(if s.split_search { &CLOSE } else { &SEARCH }, 16.).color(p.muted))
                .on_press(|s: &mut State, tx: &mut Tx| {
                    s.split_search = !s.split_search;
                    s.input = TextEdit::new("");
                    s.menu = 0;
                    if s.split_search {
                        tx.focus_when_shown("preset-search", false);
                    }
                }),
        )
        .child(glyph(
            "library-back",
            "Back to split settings",
            &BACK,
            p,
            Command::Show(Panel::SplitSettings),
        ));
    let mut main = col().w(width).h_full().gap(12.).child(head);
    if !sidebar && !s.split_search {
        let mut categories = row().w_full().flex_wrap().gap(4.);
        for (i, category) in CATEGORIES.iter().enumerate() {
            categories = categories.child(
                button(&format!("category-{i}"), category, p)
                    .h(27.)
                    .px(7.)
                    .fill(if i == s.split_category {
                        p.selected
                    } else {
                        p.bg
                    })
                    .child(label(*category, 11.5, REGULAR, p.ink))
                    .on_press(move |s: &mut State| {
                        s.split_category = i;
                        s.menu = 0;
                    }),
            )
        }
        main = main.child(categories);
    }
    let mut banner = row()
        .w_full()
        .h(if width < 480. { 52. } else { 75. })
        .center_y()
        .px(14.)
        .radius(11.)
        .border(1., p.rule);
    if width >= 480. {
        banner = banner
            .child(
                col()
                    .gap(6.)
                    .child(label("Build your own", 14., REGULAR, p.ink))
                    .child(label(
                        "Start with a custom Gmail search.",
                        12.,
                        REGULAR,
                        p.muted,
                    )),
            )
            .child(spacer());
    }
    banner = banner.child(primary("build-split", "Build Your Own", p, Panel::Split));
    let cols = if width >= 680. {
        3
    } else if width >= 420. {
        2
    } else {
        1
    };
    let gap = if cols == 3 { 26. } else { 14. };
    let card_width = (width - (cols - 1) as f32 * gap - 4.) / cols as f32;
    let mut list = scroll(&format!("gallery-{}-{}", s.split_category, s.split_search))
        .gap(16.)
        .child(banner)
        .child(
            label(
                if s.input.text.is_empty() {
                    CATEGORIES[s.split_category]
                } else {
                    "Search results"
                },
                14.,
                REGULAR,
                p.ink,
            )
            .px(7.)
            .h(24.),
        );
    let presets: Vec<_> = s.presets().collect();
    if presets.is_empty() {
        list = list.child(label("No matching presets", 13., REGULAR, p.muted));
    }
    for (n, chunk) in presets.chunks(cols).enumerate() {
        let mut cards = row().gap(gap).w_full();
        for (j, preset) in chunk.iter().enumerate() {
            cards = cards.child(card(s, p, preset, n * cols + j, card_width));
        }
        list = list.child(cards)
    }
    layout.child(main.child(list))
}

fn sample(p: Palette, preset: &Preset) -> El {
    let symbol = match preset.name {
        "Calendar" | "Zoom" | "Calendly" => &CALENDAR,
        "Starred" | "Important" => &STAR,
        "Attachments" | "PDFs" => &CLIP,
        "GitHub" | "GitLab" | "Vercel" | "Sentry" => &BRACES,
        "Notifications" | "Shipping" => &BOLT,
        "Travel" | "Reservations" | "Itineraries" => &CLOCK,
        _ => &MAIL,
    };
    let examples = match preset.name {
        "Calendar" => Some([
            "Weekly team sync",
            "Invitation: project kickoff",
            "Design review",
        ]),
        "Receipts" => Some([
            "Your receipt",
            "Order confirmation",
            "Your purchase receipt",
        ]),
        "GitHub" => Some([
            "Review requested",
            "New pull request",
            "Issue assigned to you",
        ]),
        "Travel" => Some([
            "Flight confirmation",
            "Check in for your flight",
            "Your gate has changed",
        ]),
        "Attachments" => Some(["Project brief.pdf", "Photos from the trip", "Proposal.docx"]),
        _ => None,
    };
    let mut preview = col()
        .fill(p.bg)
        .radius(4.)
        .w_full()
        .h(91.)
        .padding(11.)
        .gap(7.)
        .child(
            row()
                .h(16.)
                .center_y()
                .gap(6.)
                .child(line(preset.name, 12., REGULAR, p.muted))
                .child(icon(symbol, 11.).color(p.soft)),
        );
    for (index, n) in [40., 56., 48.].into_iter().enumerate() {
        let subject = if let Some(examples) = examples {
            line(examples[index], 8., REGULAR, p.muted)
        } else {
            el().w(0.).grow(1.).h(7.).radius(2.).fill(p.selected)
        };
        preview = preview.child(
            row()
                .w_full()
                .center_y()
                .gap(15.)
                .child(el().w(n).h(7.).radius(2.).fill(p.rule))
                .child(subject),
        );
    }
    col()
        .w_full()
        .h(103.)
        .border(1., p.rule)
        .radius(5.)
        .fill(p.selected)
        .padding(10.)
        .clip_rounded(5.)
        .child(preview)
}
fn card(s: &State, p: Palette, preset: &'static Preset, i: usize, width: f32) -> El {
    let active = s.split_active(preset.query);
    let mut title =
        row()
            .w_full()
            .gap(6.)
            .center_y()
            .px(7.)
            .child(line(preset.name, 12.5, MEDIUM, p.ink));
    if active {
        title = title.child(icon(&CHECK, 14.).color(p.muted))
    }
    col()
        .key(format!("choice-{i}"))
        .role("button")
        .label(preset.name)
        .focusable(true)
        .w(width)
        .h(180.)
        .radius(6.)
        .gap(9.)
        .hover_fill(p.hover)
        .child(sample(p, preset))
        .child(title)
        .child(
            label(preset.description, 12., REGULAR, p.muted)
                .px(7.)
                .w_full()
                .wrap(),
        )
        .on_press(move |s: &mut State| {
            s.edit_split(preset.query);
        })
}
