use super::*;

fn checkbox(key: &str, title: &str, on: bool, l: Layout) -> El {
    let p = l.p;
    let mut box_el = el()
        .size(14., 14.)
        .radius(2.)
        .border(1., if on { p.ink } else { p.soft })
        .center();
    if on {
        box_el = box_el.fill(p.ink).child(icon(&CHECK, 12.).color(p.bg));
    }
    button(key, title, p)
        .w_full()
        .min_h(if l.phone { 42. } else { 27. })
        .gap(11.)
        .child(box_el)
        .child(label(title, 12., REGULAR, p.muted).w(0.).grow(1.).wrap())
}

fn options(s: &State, l: Layout) -> El {
    let opts = &s.split_form.options;
    let mut rows = col().w_full();
    if s.split_form.original != CALENDAR_QUERY {
        rows = rows.child(
            checkbox(
                "split-also",
                "Also show matching conversations in Important or Other",
                opts.also_in_inbox,
                l,
            )
            .on_press(|s: &mut State| {
                s.split_form.options.also_in_inbox = !s.split_form.options.also_in_inbox
            }),
        );
    }
    rows.child(
        checkbox(
            "split-hide",
            "Hide this Split Inbox when empty",
            opts.hide_empty,
            l,
        )
        .on_press(|s: &mut State| {
            s.split_form.options.hide_empty = !s.split_form.options.hide_empty
        }),
    )
}

fn labels(s: &State, l: Layout) -> El {
    let p = l.p;
    let mut list = scroll("auto-label-list").gap(4.).px(22.).py(12.);
    let available = s.auto_labels();
    if available.is_empty() {
        list = list.child(
            label(
                "Create an auto label in Settings under Triage to use it here.",
                13.,
                REGULAR,
                p.muted,
            )
            .w_full()
            .wrap(),
        );
    }
    for (i, name) in available.into_iter().enumerate() {
        let checked = s.split_form.options.labels.contains(&name);
        list = list.child(
            checkbox(
                &format!("auto-label-{i}"),
                name.trim_start_matches("Iridium/"),
                checked,
                l,
            )
            .on_press(move |s: &mut State| {
                let selected = &mut s.split_form.options.labels;
                if checked {
                    selected.retain(|n| *n != name)
                } else {
                    selected.push(name.clone())
                }
            }),
        );
    }
    col()
        .w_full()
        .h_full()
        .child(
            row()
                .h(60.)
                .w_full()
                .px(22.)
                .center_y()
                .child(label("Auto Labels", 16., REGULAR, p.ink))
                .child(spacer())
                .child(
                    button("labels-done", "Done", p)
                        .px(12.)
                        .h(32.)
                        .child(label("Done", 14., REGULAR, p.ink))
                        .on_press(|s: &mut State| s.split_form.picking_labels = false),
                ),
        )
        .child(rule(p))
        .child(list)
}

fn custom(s: &State, l: Layout, pad: f32) -> El {
    let p = l.p;
    let form = &s.split_form;
    let mut body = scroll("custom-split").px(pad).py(9.).gap(10.);
    for (is_name, title, key, hint) in [
        (true, "Name", "split-name", "Enter a Split Inbox name"),
        (
            false,
            "Definition",
            "split-definition",
            "Enter a Gmail search query",
        ),
    ] {
        let mut input = text_input(
            if is_name {
                &form.name
            } else {
                &form.definition
            },
            ui_font(12.5, REGULAR),
        )
        .key(key)
        .label(title)
        .w_full()
        .h(31.)
        .single_line()
        .color(p.ink)
        .placeholder(hint, p.soft)
        .on_edit(move |s: &mut State| {
            if is_name {
                &mut s.split_form.name
            } else {
                &mut s.split_form.definition
            }
        });
        if is_name {
            input = input.autofocus();
        }
        body = body.child(
            col()
                .w_full()
                .gap(5.)
                .child(label(title, 12.5, MEDIUM, p.ink).h(20.))
                .child(input)
                .child(rule(p)),
        );
    }
    body=body.child(label("Match a sender, recipient, subject or label. For example,",12.,REGULAR,p.muted).wrap().w_full())
        .child(label("•  from:alice@example.com OR to:team@example.com\n•  subject:\"survey results\"\n•  label:\"Team Updates\"",12.,REGULAR,p.muted).wrap().w_full())
        .child(row().center_y().gap(5.).h(24.).child(label("Auto Labels",12.5,MEDIUM,p.ink)).child(icon(&SPARKLE,13.).color(p.muted)));
    let op = if form.options.require_all {
        "AND"
    } else {
        "OR"
    };
    let selection = if form.options.labels.is_empty() {
        "Select Auto Labels".into()
    } else {
        form.options
            .labels
            .iter()
            .map(|s| s.trim_start_matches("Iridium/"))
            .collect::<Vec<_>>()
            .join(", ")
    };
    body.child(
        row()
            .w_full()
            .gap(12.)
            .child(
                button("split-operator", "Change label operator", p)
                    .w(50.)
                    .h(32.)
                    .gap(5.)
                    .child(label(op, 12., REGULAR, p.ink))
                    .child(icon(&DOWN, 13.).color(p.soft))
                    .on_press(|s: &mut State| {
                        s.split_form.options.require_all = !s.split_form.options.require_all
                    }),
            )
            .child(
                button("split-labels", "Select Auto Labels", p)
                    .w(0.)
                    .grow(1.)
                    .h(32.)
                    .gap(6.)
                    .child(line(selection, 12., REGULAR, p.muted))
                    .child(spacer())
                    .child(icon(&DOWN, 13.).color(p.soft))
                    .on_press(|s: &mut State| s.split_form.picking_labels = true),
            ),
    )
    .child(rule(p))
    .child(options(s, l))
}

pub(super) fn view(s: &State, l: Layout, w: f32, h: f32, title: &str) -> El {
    let form = &s.split_form;
    if form.picking_labels {
        return labels(s, l);
    }
    let p = l.p;
    let pad = if w < 480. { 18. } else { 32. };
    let preset = form.preset();
    let active = s.split_active(&form.original);
    let head = row()
        .w_full()
        .h(51.)
        .center_y()
        .px(pad)
        .child(line(title, 16., REGULAR, p.ink))
        .child(spacer())
        .child(glyph("split-back", "Back", &BACK, p, Command::Back));
    let mut view = col().w_full().h_full();
    if let Some(preset) = preset {
        let mut banner = col().w_full().fill(p.hover).child(head);
        if h >= 360. {
            let mut preview = row().w_full().h(103.).gap(16.).px(pad).center_y().child(
                label(preset.description, 14., REGULAR, p.ink)
                    .w(0.)
                    .grow(1.)
                    .wrap(),
            );
            if w >= 475. {
                preview = preview.child(sample(p, preset).w(212.));
            }
            banner = banner.child(preview);
        }
        let description=match preset.query{
            CALENDAR_QUERY=>"Conversations with calendar invitations or Google Calendar notifications appear here.".to_string(),
            "is:starred"=>"All conversations you star appear in this Split Inbox.".to_string(),
            q=>format!("This Split Inbox shows conversations that match the Gmail search “{q}”."),
        };
        view = view
            .child(banner)
            .child(
                scroll("preset-details")
                    .px(pad)
                    .py(22.)
                    .gap(17.)
                    .child(label("Definition", 12.5, MEDIUM, p.ink))
                    .child(label(description, 12.5, REGULAR, p.ink).w_full().wrap())
                    .child(options(s, l)),
            )
            .child(rule(p));
    } else {
        view = view.child(head).child(custom(s, l, pad));
    }
    let mut footer = row().w_full().h(66.).px(pad).center_y().gap(10.);
    if active {
        footer = footer.child(
            button("split-off", "Turn off Split Inbox", p)
                .h(34.)
                .child(line("Turn off Split Inbox", 14., REGULAR, p.muted))
                .on_press(|s: &mut State| {
                    s.set_split(&s.split_form.original.clone(), false);
                    s.show(Panel::SplitSettings);
                }),
        );
    }
    footer = footer.child(spacer());
    if preset.is_none() {
        footer = footer.child(link("split-cancel", "Cancel", p, Command::Back));
    }
    let action = if active {
        "Save"
    } else if preset.is_some() || !form.original.is_empty() {
        "Turn on Split Inbox"
    } else {
        "Create"
    };
    let valid = form.valid();
    let mut save = button("split-save", action, p)
        .h(34.)
        .px(13.)
        .radius(8.)
        .fill(if valid { p.ink } else { p.soft })
        .hover_fill(p.muted)
        .child(label(action, 14., REGULAR, p.bg));
    if valid {
        save = save.on_press(|s: &mut State| s.save_split());
    }
    view.child(footer.child(save))
}
