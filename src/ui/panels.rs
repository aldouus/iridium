use super::*;
use Panel::*;
use iridium_types::Change;

pub fn overlay(s: &State, l: Layout) -> El {
    let kind = s.panel;
    let dark = matches!(kind, Commands | Remind | Schedule | Label | Move | Snippets);
    let p = if dark { Palette::new(true) } else { l.p };
    let scheduling = matches!(kind, Remind | Schedule | Scheduled) && l.aside > 0.;
    let area = if scheduling { l.main } else { l.w };
    let w = (area - 24.).min(if dark { 632. } else { 520. });
    let max_h = (l.h - 32.).clamp(100., if kind == Commands { 372. } else { 630. });
    let (title, prompt) = match kind {
        Commands => ("Iridium Command", "Type a command"),
        Search => return search::overlay(s, l),
        Remind => ("Remind me", "Try tomorrow at 3pm or 30m"),
        Scheduled => ("Message preview", ""),
        Schedule => (
            if s.scheduled.is_some() {
                "Reschedule"
            } else {
                "Send later"
            },
            "Try tomorrow at 3pm or 30m",
        ),
        Label => ("Label", "Find or create a label"),
        Move => ("Move to", "Find or create a label"),
        Shortcuts => ("Keyboard shortcuts", "Filter shortcuts"),
        Delivery => ("Delivery settings", ""),
        Rules => ("Automatic actions for new mail", ""),
        Rule => ("New sender rule", ""),
        Library | SplitSettings | Split => return splits::overlay(s, l),
        DefaultFrom => ("Default sender", ""),
        Ask => (
            "Ask local AI · sends text to localhost:11434",
            "Ask about this thread or draft",
        ),
        Answer => ("Local AI", ""),
        Summary => ("Conversation highlights", ""),
        Availability => ("Copy a free hour · local time", ""),
        JumpLabel => ("Go to label", "Find a label"),
        Resources => ("Links and attachments", ""),
        Comment => ("Private comments on this device", "Write a comment"),
        Reaction => ("React to the last comment", ""),
        Color => ("Text color", ""),
        Hyperlink => ("Link", "https://"),
        Emoji => ("Insert emoji", ""),
        Find => ("Find in page", "Find text"),
        Accounts => ("Accounts", ""),
        Snippets => ("Snippets", ""),
        LocalDrafts => ("Drafts on this device", ""),
        SaveSnippet => ("Save snippet", ""),
        Disconnect => ("Disconnect account", ""),
        ConfirmLogout => ("Sign out", ""),
        Preferences => ("Personalization", ""),
        Folders => return backdrop(l).child(drawer::view(s, l)),
        Day => {
            let Some(day) = s.agenda_day() else {
                return el();
            };
            let width = l.w.min(412.);
            let mut day_view = calendar::sidebar(
                s,
                Layout {
                    aside: width + 1.,
                    ..l
                },
                day,
            )
            .absolute(l.w - width, 0.)
            .h(l.h)
            .modal_tx(true, |s: &mut State, _| s.back());
            if s.agenda.popover.is_some() {
                day_view = day_view.child(calendar::popover(s, l));
            }
            return backdrop(l).child(day_view);
        }
        Event => return calendar::popover(s, l),
        Attachment => return attachments::preview(s, l),
        None => ("", ""),
    };
    let padx = if l.phone { 16. } else { 28. };
    let mut dialog = col()
        .key(format!("dialog-{kind:?}"))
        .role("dialog")
        .label(title)
        .w(w)
        .max_h(max_h)
        .radius(12.)
        .fill(p.bg)
        .border(1., p.rule)
        .shadow(12., 42., gray(0).alpha(0.28))
        .modal_tx(true, |s: &mut State, _| s.back());
    let mut head = row()
        .w_full()
        .h(52.)
        .center_y()
        .pl(padx)
        .pr(if kind == Commands { 10. } else { padx })
        .gap(10.);
    if kind != Commands {
        let symbol = match kind {
            Schedule | Remind => &CLOCK,
            Accounts => &USER,
            Snippets => &BRACES,
            _ => &BOLT,
        };
        head = head.child(icon(symbol, 17.).color(p.muted));
    }
    head = head.child(label(title, 15., MEDIUM, p.ink)).child(spacer());
    if kind == Remind || (kind == Schedule && s.schedule_has_thread()) {
        head = head.child(
            button("mode", "Reply condition", p)
                .px(8.)
                .h(32.)
                .child(label(
                    if s.if_no_reply {
                        "If no reply"
                    } else {
                        "Regardless"
                    },
                    12.,
                    REGULAR,
                    p.muted,
                ))
                .on_press(|s: &mut State| s.if_no_reply = !s.if_no_reply),
        )
    }
    dialog = dialog
        .child(
            head.child(
                button("close", "Close", p)
                    .size(32., 32.)
                    .child(icon(&CLOSE, 16.).color(p.muted))
                    .on_press(|s: &mut State| s.back()),
            ),
        )
        .child(rule(p));
    if !prompt.is_empty() {
        dialog = dialog.child(
            text_input(&s.input, ui_font(if dark { 18. } else { 15. }, REGULAR))
                .key("input")
                .label(title)
                .autofocus()
                .single_line()
                .w_full()
                .h(65.)
                .px(padx)
                .py(20.)
                .color(p.ink)
                .placeholder(prompt, p.soft)
                .on_edit(|s: &mut State| &mut s.input)
                .on_input_change(|s: &mut State, tx: &mut Tx| {
                    s.menu = 0;
                    if matches!(s.panel, Remind | Schedule) {
                        s.agenda.browse = Option::None;
                        tx.scroll_to_y("choices", 0.);
                    }
                })
                .on_submit(|s: &mut State, tx: &mut Tx| s.submit(tx)),
        );
    }
    let choices = s.choices();
    if !choices.is_empty() {
        let reserve = match kind {
            Snippets | LocalDrafts => 126.,
            Label | Move => 190.,
            _ if prompt.is_empty() => 70.,
            _ => 135.,
        };
        let rows = ((max_h - reserve) / 44.).floor().max(1.);
        let height = (choices.len() as f32).min(rows) * 44.;
        let mut items = col()
            .key("choices")
            .w_full()
            .h(height)
            .shrink()
            .min_h(0.)
            .scroll(ScrollSpec {
                stick_bottom: false,
            });
        let mut last_section = Option::None;
        let reference = (kind == Shortcuts).then(|| crate::commands::commands(s));
        for (i, (name, hint)) in choices.iter().enumerate() {
            if matches!(kind, Remind | Schedule) && hint.is_empty() {
                items = items.child(
                    row()
                        .key("time-hint")
                        .h(44.)
                        .px(padx)
                        .center_y()
                        .child(line(name, 14., REGULAR, p.muted)),
                );
                continue;
            }
            if let Some(reference) = &reference {
                let section = crate::commands::section(reference[i].0, name, hint);
                if last_section != Some(section) {
                    items = items.child(row().h(42.).center_y().px(padx).child(label(
                        crate::commands::SECTIONS[section],
                        14.,
                        MEDIUM,
                        p.ink,
                    )));
                    last_section = Some(section);
                }
                let mut keys = row().gap(4.).center_y();
                for key in hint.split_whitespace() {
                    let key = match key {
                        "UP" => "↑",
                        "DOWN" => "↓",
                        "LEFT" => "←",
                        "⇧" => "shift",
                        "TAB" => "tab",
                        "ENTER" => "enter",
                        k => k,
                    };
                    keys = keys.child(
                        row()
                            .h(21.)
                            .min_w(21.)
                            .px(5.)
                            .radius(4.)
                            .center()
                            .fill(gray(116))
                            .child(label(key, 12., REGULAR, gray(LIGHT))),
                    );
                }
                items = items.child(
                    row()
                        .key(format!("choice-{i}"))
                        .w_full()
                        .px(padx)
                        .gap(8.)
                        .h(34.)
                        .center_y()
                        .child(line(name, 14., REGULAR, p.ink).w((w - 2. * padx) * 0.55))
                        .child(keys),
                );
                continue;
            }
            let mut item = button(&format!("choice-{i}"), name, p)
                .w_full()
                .h(44.)
                .radius(0.)
                .px(padx)
                .gap(12.);
            if i == s.menu {
                item = item.fill(p.selected)
            }
            let title = line(name, 14., REGULAR, p.ink);
            item = if matches!(kind, Schedule | Remind) {
                item.child(title.w(0.).grow(1.))
            } else {
                item.child(title).child(spacer())
            };
            if !hint.is_empty() {
                item = item.child(line(hint, 12., REGULAR, p.muted).max_w(w * 0.38))
            }
            items = items.child(item.on_press(move |s: &mut State, tx: &mut Tx| {
                s.menu = i;
                if matches!(s.panel, Label | Move)
                    && let Some((choice, _)) = s.choices().get(i)
                {
                    s.input.replace_text(choice.clone())
                }
                s.submit(tx)
            }));
        }
        dialog = dialog.child(items)
    } else if matches!(kind, Commands | Shortcuts) {
        dialog = dialog.child(
            label("No matching commands", 14., REGULAR, p.muted)
                .px(padx)
                .h(44.),
        );
    }
    let mut footer = col().w_full().px(padx).gap(8.);
    match kind {
        Scheduled => {
            if let Some((job, d)) = &s.scheduled {
                let pending = job.state == "pending";
                let status = if pending {
                    format!(
                        "{} · {}",
                        stamp(job.due, "%b %-d, %-I:%M %p"),
                        if job.cancel_on_reply {
                            "If no reply"
                        } else {
                            "Regardless"
                        }
                    )
                } else {
                    "Restored draft".into()
                };
                let mut actions = row().w_full().center_y().gap(8.).child(
                    button("edit-scheduled", "Edit draft", p)
                        .h(34.)
                        .child(label("Edit", 13., MEDIUM, p.ink))
                        .on_press(|s: &mut State| {
                            if let Some((j, _)) = &s.scheduled {
                                s.change_schedule(j.clone(), Option::None, true)
                            }
                        }),
                );
                if pending {
                    actions = actions
                        .child(link("reschedule", "Reschedule", p, Command::Show(Schedule)))
                        .child(
                            button("cancel-scheduled", "Cancel send", p)
                                .h(34.)
                                .child(label("Cancel send", 13., REGULAR, p.ink))
                                .on_press(|s: &mut State| {
                                    if let Some((j, _)) = &s.scheduled {
                                        s.change_schedule(j.clone(), Option::None, false)
                                    }
                                }),
                        );
                }
                footer = footer
                    .child(label(status, 12., REGULAR, p.muted))
                    .child(actions);
                if pending {
                    footer = footer.child(label(
                        "Editing stops the scheduled send.",
                        12.,
                        REGULAR,
                        p.muted,
                    ));
                }
                footer = footer
                    .child(rule(p))
                    .child(label(&d.subject, 16., MEDIUM, p.ink).wrap_anywhere());
                for (name, value) in [
                    ("From", &d.from),
                    ("To", &d.to),
                    ("Cc", &d.cc),
                    ("Bcc", &d.bcc),
                ] {
                    if !value.is_empty() {
                        footer = footer.child(
                            label(format!("{name}   {value}"), 12., REGULAR, p.muted)
                                .wrap_anywhere(),
                        );
                    }
                }
                for file in &d.files {
                    footer = footer.child(line(&file.name, 12., REGULAR, p.muted));
                }
                footer = footer.child(rule(p)).child(
                    text(&d.body)
                        .font(TextStyle::new(14., REGULAR).lh(21.))
                        .color(p.ink)
                        .wrap_anywhere()
                        .selectable(true),
                );
            }
        }
        Accounts => {
            for (i, account) in s.device.identity.accounts.iter().enumerate() {
                let id = account.id.clone();
                let first = id.clone();
                let mut item = row().w_full().center_y().gap(6.).child(
                    button(&format!("account-{i}"), &account.email, p)
                        .grow(1.)
                        .h(42.)
                        .gap(8.)
                        .child(label(format!("⌘ {}", i + 1), 12., REGULAR, p.soft))
                        .child(line(&account.email, 14., REGULAR, p.ink))
                        .child(spacer())
                        .on_press(move |s: &mut State| s.switch(id.clone())),
                );
                if i > 0 {
                    item = item.child(
                        button(&format!("first-{i}"), "Make first", p)
                            .h(35.)
                            .child(label("Make first", 12., REGULAR, p.muted))
                            .on_press(move |s: &mut State| s.reorder(first.clone())),
                    )
                }
                footer = footer.child(item);
            }
            if s.sample() {
                footer = footer
                    .child(label("Demo mailbox", 15., MEDIUM, p.ink))
                    .child(
                        label(
                            "Connect Google to read and send real mail.",
                            13.,
                            REGULAR,
                            p.muted,
                        )
                        .wrap(),
                    )
            }
            footer = footer
                .child(link("add-account", "Connect Google", p, Command::Connect).fill(p.selected));
            if !s.sample() {
                if !s.device.account.is_empty() {
                    footer = footer.child(link(
                        "disconnect",
                        "Disconnect this account",
                        p,
                        Command::Show(Disconnect),
                    ))
                }
                footer = footer.child(link("logout", "Sign out", p, Command::Show(ConfirmLogout)));
            }
        }
        Summary | Answer => {
            footer = footer.child(
                scroll("answer").h((max_h - 130.).min(340.)).child(
                    text(s.answer.clone())
                        .font(ui_font(14., REGULAR))
                        .color(p.ink)
                        .wrap(),
                ),
            );
        }
        Preferences | SaveSnippet | Delivery | Rule => {
            let titles = if kind == Rule {
                vec![
                    "Sender email",
                    "Label under Iridium (optional)",
                    "Auto archive (yes or no)",
                    "Auto draft (yes or no)",
                ]
            } else if kind == Delivery {
                vec![
                    "Signature",
                    "Auto Bcc",
                    "Exclude addresses or domains",
                    "First reminder preset",
                ]
            } else if kind == Preferences {
                vec!["Voice", "Facts", "Language", "Scheduling"]
            } else {
                vec!["Name", "Subject", "Text"]
            };
            for (i, name) in titles.iter().enumerate() {
                let mut field = text_input(&s.fields[i], ui_font(14., REGULAR))
                    .key(format!("field-{i}"))
                    .label(*name)
                    .w_full()
                    .h(if matches!(*name, "Text" | "Signature") {
                        94.
                    } else {
                        36.
                    })
                    .px(10.)
                    .radius(5.)
                    .border(1., p.rule)
                    .color(p.ink)
                    .on_edit(move |s: &mut State| &mut s.fields[i]);
                if i == 0 {
                    field = field.autofocus()
                }
                footer = footer.child(label(*name, 12., REGULAR, p.muted)).child(
                    if matches!(*name, "Text" | "Signature") {
                        field.wrap()
                    } else {
                        field.single_line()
                    },
                );
            }
            if kind == SaveSnippet {
                footer = footer.child(
                    button("shared", "Shared", p)
                        .h(30.)
                        .child(label(
                            if s.settings_shared {
                                "Shared"
                            } else {
                                "Private"
                            },
                            13.,
                            REGULAR,
                            p.muted,
                        ))
                        .on_press(|s: &mut State| s.settings_shared = !s.settings_shared),
                );
                if !s.snippet_id.is_empty() {
                    footer = footer.child(
                        button("delete-snippet", "Delete snippet", p)
                            .h(30.)
                            .child(label("Delete snippet", 13., REGULAR, p.ink))
                            .on_press(|s: &mut State| {
                                s.service(Change::DeleteSnippet {
                                    id: s.snippet_id.clone(),
                                });
                                s.panel = None;
                            }),
                    );
                }
            }
        }
        Disconnect | ConfirmLogout => {
            footer = footer.child(
                label(
                    if kind == Disconnect {
                        format!(
                            "Remove {} and its schedules, preferences and snippets from Iridium?",
                            s.email()
                        )
                    } else {
                        "End this session?".into()
                    },
                    14.,
                    REGULAR,
                    p.ink,
                )
                .wrap(),
            );
        }
        LocalDrafts => {
            if s.mail.local_drafts.is_empty() {
                footer = footer.child(label("No unfinished drafts", 14., REGULAR, p.muted));
            }
            footer = footer.child(link(
                "new-message",
                "New message",
                p,
                Command::Compose("new"),
            ));
        }
        Snippets => {
            footer = footer.child(link(
                "new-snippet",
                "New snippet",
                p,
                Command::Show(SaveSnippet),
            ))
        }
        _ => (),
    }
    if matches!(
        kind,
        Preferences
            | Delivery
            | Rule
            | Ask
            | Comment
            | Hyperlink
            | SaveSnippet
            | Disconnect
            | ConfirmLogout
            | Label
            | Move
    ) {
        let action = match kind {
            Disconnect => "Disconnect",
            ConfirmLogout => "Sign out",
            Ask => "Ask",
            Comment => "Add comment",
            Hyperlink => "Insert",
            Label | Move => "Apply",
            _ => "Save",
        };
        footer = footer.child(
            button("submit", action, p)
                .w_full()
                .h(38.)
                .fill(p.ink)
                .hover_fill(p.muted)
                .child(label(action, 13., MEDIUM, p.bg))
                .on_press(|s: &mut State, tx: &mut Tx| s.submit(tx)),
        );
    }
    if !matches!(kind, Commands | Shortcuts | Remind | Schedule) {
        dialog = dialog.child(footer.py(14.).shrink().min_h(0.).scroll(ScrollSpec {
            stick_bottom: false,
        }))
    } else {
        dialog = dialog.child(el().h(12.))
    }
    // Dim the full workspace but keep the scheduling dialog beside the calendar.
    backdrop(l).child(el().w(area).h_full().center().child(dialog))
}
