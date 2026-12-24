use super::*;
mod header;
mod history;
mod html;
mod invitation;
mod message;

fn native_reader(s: &State) -> bool {
    cfg!(target_os = "ios") && s.screen == Screen::Reader
}

fn page_width(s: &State, l: Layout) -> f32 {
    if native_reader(s) {
        return (l.main - 40.).clamp(1., 685.);
    }
    let invitation = s
        .current()
        .is_some_and(|t| t.messages.iter().any(|m| !m.invitations.is_empty()));
    (l.main - if l.phone { 18. } else { 100. }).min(if invitation { 704. } else { 685. })
}

fn body_width(s: &State, l: Layout) -> f32 {
    if native_reader(s) {
        return page_width(s, l);
    }
    page_width(s, l) - if l.phone { 34. } else { 64. }
}

// Keep the last line and notices clear of the floating controls. The compact
// layout in MessageController puts both groups on a single row.
pub(super) fn controls_inset(l: Layout) -> f32 {
    if l.h < 400. && l.w >= 560. { 80. } else { 144. }
}

fn mobile_reader(s: &State, l: Layout, thread: &Thread, content: El) -> El {
    let width = page_width(s, l);
    let mut heading = col().w_full().pt(8.).pb(7.).child(
        text(thread.last().subject.clone())
            .font(ui_font(19., MEDIUM).lh(25.))
            .color(l.p.ink)
            .w_full()
            .wrap_anywhere(),
    );
    if !thread.last().unsubscribe.is_empty() {
        heading = heading.child(
            row().pt(4.).child(
                button("reader-unsubscribe", "Unsubscribe", l.p)
                    .h(44.)
                    .child(label("Unsubscribe", 15., REGULAR, html::blue(l.p.dark)))
                    .on_press(|s: &mut State, tx: &mut Tx| s.run(Command::Unsubscribe, tx)),
            ),
        );
    }
    scroll("reading-scroll").child(
        row().pl((l.main - width) / 2.).child(
            col()
                .key("reading-column")
                .w(width)
                .child(heading)
                .child(content)
                .child(el().h(controls_inset(l))),
        ),
    )
}

fn page(s: &State, l: Layout, title: &str, content: El) -> El {
    let p = l.p;
    let width = page_width(s, l);
    let event = s.reading_invite().is_some();
    let margin = if l.phone {
        9.
    } else if event {
        (l.main - width) / 2.
    } else {
        ((l.w - width) * 0.5).min(l.main - width - 40.).max(50.)
    };
    let mut head = row().w_full().gap(6.).px(if l.phone { 5. } else { 18. });
    head = if event {
        head.pt(if l.phone { 12. } else { 20. }).pb(18.)
    } else {
        head.center_y().h(if l.phone { 62. } else { 76. })
    };
    let subject = if event {
        let mut title = col().w(0.).grow(1.).gap(6.).child(
            label(title, if l.phone { 17. } else { 20. }, REGULAR, p.ink)
                .font(
                    ui_font(if l.phone { 17. } else { 20. }, REGULAR).lh(if l.phone {
                        24.
                    } else {
                        31.
                    }),
                )
                .key("invite-subject")
                .w_full()
                .wrap_anywhere(),
        );
        if s.current()
            .is_some_and(|t| !t.last().unsubscribe.is_empty())
        {
            title = title.child(
                row().child(
                    button("reader-unsubscribe", "Unsubscribe", p)
                        .h(25.)
                        .child(label("Unsubscribe", 12., REGULAR, p.muted))
                        .on_press(|s: &mut State, tx: &mut Tx| s.run(Command::Unsubscribe, tx)),
                ),
            );
        }
        title
    } else {
        line(title, if l.phone { 18. } else { 21. }, MEDIUM, p.ink).grow(1.)
    };
    head = head
        .child(glyph("back", "Back", &BACK, p, Command::Back).size(36., 38.))
        .child(el().w(if l.phone {
            0.
        } else if event {
            (margin - 32.).max(0.)
        } else {
            (margin - 38.).max(0.)
        }))
        .child(subject);
    if s.screen == Screen::Reader {
        if !l.phone {
            head = head
                .child(glyph(
                    "reader-done",
                    "Mark Done",
                    &CHECK,
                    p,
                    Command::Act(Action::Done),
                ))
                .child(glyph(
                    "reader-remind",
                    "Remind me",
                    &CLOCK,
                    p,
                    Command::Show(Panel::Remind),
                ));
        }
        head = head.child(glyph(
            "reader-more",
            "Command",
            &BOLT,
            p,
            Command::Show(Panel::Commands),
        ));
    }
    if !l.phone && s.screen == Screen::Reader {
        head = head
            .child(glyph(
                "previous",
                "Previous conversation",
                &UP,
                p,
                Command::Step(-1, false),
            ))
            .child(glyph(
                "next",
                "Next conversation",
                &DOWN,
                p,
                Command::Step(1, false),
            ))
            .child(el().w((l.main - margin - width + 10.).max(0.)));
    }
    let body = col()
        .key("reading-column")
        .w(width)
        .gap(14.)
        .child(content)
        .child(el().h(40.));
    let inline_reply = !l.phone
        && !s.detached
        && s.screen == Screen::Compose
        && !s.editor.source.thread.is_empty()
        && s.editor.source.gmail_message.is_empty();
    let scroll = scroll("reading-scroll").scroll(ScrollSpec {
        stick_bottom: inline_reply,
    });
    let column = row().child(el().w(margin)).child(body);
    // UIKit supplies the compose toolbar on iOS.
    if cfg!(target_os = "ios") {
        return scroll.child(column);
    }
    if event && !l.phone {
        col().child(head).child(scroll.child(column))
    } else {
        scroll.child(head).child(column)
    }
}

fn card(p: Palette, focus: Option<Color>) -> El {
    row()
        .w_full()
        .radius(6.)
        .border(1., p.rule)
        .fill(p.bg)
        .shadow(
            if focus.is_some() { 6. } else { 1. },
            if focus.is_some() { 22. } else { 6. },
            gray(0).alpha(0.095),
        )
        .child(
            el().w(4.)
                .corners([2., 0., 0., 2.])
                .fill(focus.unwrap_or(p.rule)),
        )
}

pub fn reader(s: &State, l: Layout) -> El {
    let p = l.p;
    let Some(t) = s.current() else {
        let status = if s.navigation.fetch.is_some() {
            "Loading conversation…"
        } else {
            "This conversation is unavailable."
        };
        let back = if s.folder == Folder::Search {
            "Back to results"
        } else {
            "Back to Inbox"
        };
        return col()
            .center()
            .gap(10.)
            .child(label(status, 14., REGULAR, p.muted))
            .child(link("inbox", back, p, Command::Back));
    };
    let mut content = conversation(s, l, t);
    if let Some(notes) = s.mail.notes.get(&t.id) {
        for note in notes {
            content = content.child(paragraph(&format!("Private comment · {note}"), p));
        }
    }
    if cfg!(target_os = "ios") {
        return mobile_reader(s, l, t, content);
    }
    content = content
        .child(
            row()
                .w_full()
                .center_y()
                .gap(6.)
                .child(link("reply", "Reply", p, Command::Compose("reply")))
                .child(link("reply-all", "Reply All", p, Command::Compose("all")))
                .child(link("forward", "Forward", p, Command::Compose("forward")))
                .child(spacer())
                .child(glyph(
                    "auto-draft",
                    "Auto Draft",
                    &SPARKLE,
                    p,
                    Command::AutoDraft,
                )),
        )
        .child(el().h(60.));
    page(s, l, &t.last().subject, content)
}

fn paragraph(value: &str, p: Palette) -> El {
    let mut element = text(value.to_owned())
        .font(TextStyle::new(15., REGULAR).lh(23.))
        .color(p.ink)
        .wrap_anywhere()
        .w_full()
        .selectable(true);
    let mut spans = vec![];
    let mut offset = 0;
    for link in crate::mime::links(value) {
        let Some(index) = value[offset..].find(link) else {
            continue;
        };
        let start = offset + index;
        offset = start + link.len();
        element = element.link(rune::Link::new(start..offset, link.to_owned()));
        spans.push(rune::Span::new(start, offset).underline(p.muted));
    }
    if !spans.is_empty() {
        element = element.spans(spans).on_link(|s: &mut State, url, tx| {
            if tx.open_url(url).is_err() {
                s.toast("Iridium could not open the link.");
            }
        });
    }
    element
}

fn conversation(s: &State, l: Layout, t: &Thread) -> El {
    let flat = native_reader(s);
    let mut content = col().w_full().gap(12.);
    for (i, m) in t.messages.iter().enumerate() {
        let expanded = s.expanded.contains(&i);
        let paper = if expanded { html::palette(m, l.p) } else { l.p };
        let p = if flat { l.p } else { paper };
        let workspace = l.p;
        let l = Layout { p, ..l };
        let mut body = if flat {
            if i > 0 {
                content = content.child(rule(p));
            }
            col().w_full()
        } else {
            col()
                .w(0.)
                .grow(1.)
                .px(if l.phone { 15. } else { 30. })
                .pt(if expanded && !l.touch { 6. } else { 10. })
                .pb(10.)
                .gap(12.)
        };
        body = body.child(header::render(s, l, m, i));
        if expanded {
            for (n, invite) in m.invitations.iter().enumerate() {
                body = body.child(invitation::card(s, l, m, i, n, invite));
            }
            let message = message::render(s, Layout { p: paper, ..l }, m, i);
            body = body.child(
                if flat && m.layout.as_ref().is_some_and(|blocks| !blocks.is_empty()) {
                    col()
                        .w_full()
                        .clip_rounded(8.)
                        .fill(paper.bg)
                        .child(message)
                } else {
                    message
                },
            );
            if !m.links.is_empty() && m.layout.as_ref().is_none_or(|layout| layout.is_empty()) {
                // Keep alternate links accessible without appending every
                // tracking URL to a plain-text fallback.
                body = body.child(row().child(link(
                    &format!("message-links-{i}"),
                    "Links and attachments",
                    p,
                    Command::Show(Panel::Resources),
                )));
            }
            if !m.files.is_empty() {
                let files = m
                    .files
                    .iter()
                    .enumerate()
                    .filter(|(n, _)| {
                        !m.invitations.iter().any(|v| {
                            v.parts.contains(n)
                                || matches!(v.cover,Some(ImageSource::Part(k)) if k == *n)
                        }) && !m
                            .inline
                            .iter()
                            .flatten()
                            .any(|img| matches!(img.source, ImageSource::Part(k) if k == *n))
                    })
                    .map(|(_, file)| file)
                    .collect::<Vec<_>>();
                if !files.is_empty() {
                    body = body.child(attachments::tiles(s, l, files, Some(i)))
                }
            }
        }
        let letter = if flat {
            body
        } else {
            // A light message needs a visible marker against a dark workspace.
            let focus = (s.screen == Screen::Reader && s.message == i).then_some(
                if p.dark == workspace.dark {
                    p.ink
                } else {
                    p.soft
                },
            );
            card(p, focus).child(body)
        };
        content = content.child(letter.key(format!("letter-{i}")));
    }
    content
}

pub fn suggestions(s: &State, l: Layout, field: &str) -> El {
    let menu = &s.editor.recipients;
    let p = l.p;
    let mut list = col()
        .key("recipient-suggestions")
        .role("listbox")
        .anchored(field, rune::Side::Bottom, rune::Align::Start, 2.)
        .anchored_in("workspace")
        .anchored_margin(8.)
        .w((l.w - 24.).min(374.))
        .py(10.)
        .px(2.)
        .fill(p.bg)
        .border(1., p.rule)
        .radius(5.)
        .shadow(2., 9., gray(0).alpha(if p.dark { 0.42 } else { 0.16 }));
    if s.detached {
        list = list.anchored_scope("detached-editor");
    }
    for (i, (name, email)) in menu.options.iter().enumerate() {
        let mut address = line(email, 12.5, REGULAR, p.muted).w(0.).grow(1.);
        if let Some(start) = email.find(&menu.query) {
            address = address.spans(vec![
                rune::Span::new(start, start + menu.query.len()).color(p.ink),
            ]);
        }
        let mut item = row()
            .key(format!("recipient-{i}"))
            .role("option")
            .label(email)
            .preserve_focus_on_press(true)
            .h(32.)
            .w_full()
            .center_y()
            .px(14.)
            .gap(8.)
            .hover_fill(p.hover)
            .on_press(move |s: &mut State, _: &mut Tx| s.accept_recipient(i))
            .child(line(name, 12.5, REGULAR, p.ink).w(0.).grow(1.))
            .child(address);
        if i == menu.selected {
            item = item.fill(if p.dark { gray(68) } else { p.selected });
        }
        list = list.child(item);
    }
    list
}

fn address(
    name: &'static str,
    value: &TextEdit,
    edit: fn(&mut State) -> &mut TextEdit,
    p: Palette,
    focus: bool,
) -> El {
    let mut field = text_input(value, ui_font(14., REGULAR))
        .key(name)
        .label(name)
        .w(0.)
        .grow(1.)
        .h(32.)
        .py(7.)
        .single_line()
        .color(p.ink)
        .on_edit(edit)
        .on_focus_change(move |s: &mut State, focused, _| {
            if !focused && s.editor.recipients.field == Some(name) {
                s.editor.recipients.field = None;
            }
        })
        .on_input_change(move |s: &mut State, _| {
            s.update_recipients(name);
            s.dirty();
        });
    if focus {
        field = field.autofocus()
    }
    row()
        .w_full()
        .center_y()
        .child(label(name, 13., REGULAR, p.muted).w(54.))
        .child(field)
}

pub fn compose(s: &State, l: Layout) -> El {
    let p = l.p;
    let e = &s.editor;
    let thread = s
        .mail
        .threads
        .iter()
        .find(|t| !s.detached && t.id == e.source.thread && e.source.gmail_message.is_empty());
    let title = if s.detached {
        "Separate draft"
    } else if !e.source.gmail_message.is_empty() {
        "Edit Draft"
    } else if e.source.thread.is_empty() {
        "New Message"
    } else {
        thread.map_or("Reply", |t| t.last().subject.as_str())
    };
    let mut body = col()
        .w(0.)
        .grow(1.)
        .px(if l.phone { 14. } else { 28. })
        .py(12.);
    body = body
        .child(
            row()
                .center_y()
                .h(30.)
                .child(label("From", 13., REGULAR, p.muted).w(54.))
                .child(
                    link("from", &e.source.from, p, Command::Cycle)
                        .px(0.)
                        .shrink(),
                )
                .child(spacer())
                .child(
                    glyph("tracking", "Read status", &EYE, p, Command::Track)
                        .fill(if e.source.track { p.rule } else { p.bg }),
                ),
        )
        .child(address(
            "To",
            &e.to,
            |s| &mut s.editor.to,
            p,
            e.to.text.is_empty(),
        ))
        .child(address("Cc", &e.cc, |s| &mut s.editor.cc, p, false))
        .child(address("Bcc", &e.bcc, |s| &mut s.editor.bcc, p, false))
        .child(el().h(9.))
        .child(rule(p))
        .child(
            text_input(&e.subject, ui_font(15., REGULAR))
                .key("subject")
                .label("Subject")
                .placeholder("Subject", p.soft)
                .color(p.ink)
                .single_line()
                .w_full()
                .h(50.)
                .py(15.)
                .on_edit(|s: &mut State| &mut s.editor.subject)
                .on_input_change(|s: &mut State, _| s.dirty()),
        );
    let mut field = text_input(&e.body, TextStyle::new(15., REGULAR).lh(23.))
        .key("body")
        .spellcheck(s.mail.spellcheck)
        .label("Message body")
        .color(p.ink)
        .wrap_anywhere()
        .w_full()
        .on_edit(|s: &mut State| &mut s.editor.body)
        .on_input_change(|s: &mut State, _| s.dirty())
        .on_input_paste(|s: &mut State, c, _| s.paste(c));
    if !e.to.text.is_empty() {
        field = field.autofocus()
    }
    let min_lines = if thread.is_some() {
        6
    } else if l.phone {
        7
    } else if e.source.files.is_empty() {
        ((l.h * 0.34).clamp(180., 430.) / 23.).round() as usize
    } else {
        8
    };
    body = body.child(
        rune::auto_grow(field.min_h(min_lines as f32 * 23.), min_lines, 20)
            .key("body-scroll")
            .motion(rune::Spring::NONE),
    );
    if e.pending_files > 0 {
        body = body.child(
            label("Loading attachments…", 13., REGULAR, p.muted)
                .key("loading-files")
                .h(32.),
        );
    }
    if !e.source.files.is_empty() {
        body = body.child(
            attachments::tiles(s, l, &e.source.files, None)
                .mt(10.)
                .mb(26.),
        )
    }
    let mut tools = row()
        .w_full()
        .center_y()
        .gap(if l.phone { 0. } else { 5. })
        .h(46.)
        .child(link("send", "Send", p, Command::Send(false)).px(2.))
        .child(link(
            "schedule",
            "Send later",
            p,
            Command::Show(Panel::Schedule),
        ));
    if !l.phone {
        tools = tools.child(link("save", "Save draft", p, Command::Save))
    }
    tools = tools
        .child(spacer())
        .child(glyph(
            "compose-command",
            "Command",
            &BOLT,
            p,
            Command::Show(Panel::Commands),
        ))
        .child(glyph(
            "insert",
            "Snippets",
            &BRACES,
            p,
            Command::Show(Panel::Snippets),
        ))
        .child(
            glyph("attach", "Attach file", &CLIP, p, Command::Attach)
                .help("Attach")
                .help_keys([
                    rune::HelpKey::cmd(),
                    rune::HelpKey::shift(),
                    rune::HelpKey::text("U"),
                ])
                .help_row("Or drag files into the message"),
        )
        .child(glyph("discard", "Discard", &BIN, p, Command::Discard));
    if cfg!(target_os = "ios") {
        body = body.child(el().h(10.));
    } else if !l.phone {
        body = body.child(el().h(8.)).child(rule(p)).child(tools);
    } else {
        body = body.child(
            row()
                .center_y()
                .child(glyph(
                    "compose-command",
                    "Command",
                    &BOLT,
                    p,
                    Command::Show(Panel::Commands),
                ))
                .child(spacer())
                .child(glyph("discard", "Discard", &BIN, p, Command::Discard)),
        );
    }
    let editor = card(p, Some(p.ink))
        .key("editor")
        .border(1., if e.dragging_files { p.ink } else { p.rule })
        .on_drop_file_handles(|s: &mut State, files, _| s.attach_files(files.to_vec()))
        .on_drop_hover(|s: &mut State, over, _| s.editor.dragging_files = over)
        .drop_feedback(|_: &State, _| rune::DragOperation::Copy.into())
        .child(body);
    let content = match thread {
        Some(t) if l.phone => col()
            .w_full()
            .gap(12.)
            .child(editor)
            .child(conversation(s, l, t)),
        Some(t) => conversation(s, l, t).child(editor),
        None => editor,
    };
    page(s, l, title, content)
}
