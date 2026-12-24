use crate::{
    commands::Command,
    mail::*,
    state::{Action, Panel, Screen, State},
};
use chrono::{DateTime, Local};
use rune::{
    Color, Cx, El, Icon, ScrollSpec, TextEdit, TextStyle, Tx, col, el, icon, row, spacer, text,
    text_input,
};
mod icons;
use icons::*;
mod attachments;
pub(crate) use attachments::AttachmentImages;
mod calendar;
mod drawer;
mod inbox;
mod panels;
mod reading;
mod search;
mod splits;

const DARK: u8 = 0x10;
const LIGHT: u8 = 0xf5;

#[derive(Clone, Copy)]
struct Palette {
    dark: bool,
    bg: Color,
    side: Color,
    ink: Color,
    unread: Color,
    muted: Color,
    soft: Color,
    rule: Color,
    selected: Color,
    hover: Color,
}
fn gray(n: u8) -> Color {
    Color::srgb_u8(n, n, n)
}

fn backdrop(l: Layout) -> El {
    el().key("overlay")
        .absolute(0., 0.)
        .size(l.w, l.h)
        .fill(gray(0).alpha(0.34))
}

impl Palette {
    fn new(dark: bool) -> Self {
        let [bg, ink, muted, soft, rule, selected, hover] = if dark {
            [DARK, LIGHT, 176, 148, 57, 65, 50]
        } else {
            [LIGHT, DARK, 104, 130, 220, 232, 236]
        }
        .map(gray);
        Self {
            dark,
            bg,
            side: bg,
            ink,
            unread: gray(if dark { 176 } else { 160 }),
            muted,
            soft,
            rule,
            selected,
            hover,
        }
    }
}
#[derive(Clone, Copy)]
struct Layout {
    p: Palette,
    w: f32,
    h: f32,
    main: f32,
    aside: f32,
    phone: bool,
    touch: bool,
}
const REGULAR: f32 = 400.;
const MEDIUM: f32 = 500.;

pub(crate) fn ui_font(size: f32, weight: f32) -> TextStyle {
    TextStyle::new(size, weight).family(rune::Family::Named("PP Neue Corp"))
}

fn label(value: impl Into<String>, size: f32, weight: f32, color: Color) -> El {
    text(value.into()).font(ui_font(size, weight)).color(color)
}
fn preview(value: impl Into<String>, size: f32, color: Color) -> El {
    text(value.into())
        .font(TextStyle::new(size, REGULAR))
        .color(color)
        .max_lines(1)
        .shrink()
        .min_w(0.)
}

fn line(v: impl Into<String>, size: f32, weight: f32, c: Color) -> El {
    label(v, size, weight, c).max_lines(1).shrink().min_w(0.)
}
fn button(key: &str, name: &str, p: Palette) -> El {
    row()
        .key(key.to_owned())
        .role("button")
        .label(name.to_owned())
        .focusable(true)
        .radius(6.)
        .center()
        .hover_fill(p.hover)
        .press_fill(p.selected)
}
fn glyph(key: &str, name: &str, g: &'static Icon, p: Palette, cmd: Command) -> El {
    button(key, name, p)
        .size(30., 30.)
        .child(icon(g, 16.).color(p.muted))
        .on_press(move |s: &mut State, tx: &mut Tx| s.run(cmd, tx))
}
fn link(key: &str, name: &str, p: Palette, cmd: Command) -> El {
    button(key, name, p)
        .px(7.)
        .h(32.)
        .child(line(name, 13., REGULAR, p.ink))
        .on_press(move |s: &mut State, tx: &mut Tx| s.run(cmd, tx))
}
fn scroll(key: &str) -> El {
    col()
        .key(key.to_string())
        .w_full()
        .grow(1.)
        .shrink()
        .min_h(0.)
        .scroll(ScrollSpec {
            stick_bottom: false,
        })
}
fn rule(p: Palette) -> El {
    el().w_full().h(1.).fill(p.rule)
}
fn stamp(secs: i64, fmt: &str) -> String {
    DateTime::from_timestamp(secs, 0)
        .map(|d| d.with_timezone(&Local).format(fmt).to_string())
        .unwrap_or_default()
}
fn age(secs: i64) -> String {
    match now() - secs {
        ..60 => "Just now".into(),
        60..3600 => format!("{} min ago", (now() - secs) / 60),
        3600..86400 => format!("{} hr ago", (now() - secs) / 3600),
        _ => stamp(secs, "%a %-I:%M %p"),
    }
}
fn date(secs: i64) -> String {
    if stamp(secs, "%F") == stamp(now(), "%F") {
        stamp(secs, "%-I:%M %p")
    } else {
        stamp(secs, "%b %-d").to_uppercase()
    }
}
pub(crate) fn zone_label(at: DateTime<Local>) -> String {
    iana_time_zone::get_timezone()
        .ok()
        .and_then(|name| name.parse::<chrono_tz::Tz>().ok())
        .map(|tz| at.with_timezone(&tz).format("%Z").to_string())
        .unwrap_or_else(|| at.format("%:z").to_string())
}

pub fn view(s: &State, cx: &mut Cx<State>) -> El {
    let [top, right, bottom, left] = cx.safe_area();
    let chrome = cx.chrome_insets();
    // In full screen only the revealed system bars cover the workspace.
    let titlebar = if cx.is_full_screen() {
        0.
    } else {
        chrome.height
    };
    let top = top.max(titlebar).max(chrome.top);
    let bottom = bottom.max(cx.keyboard_inset());
    let (width, height) = cx.window_size();
    let w = (width - left - right).max(1.);
    let h = (height - top - bottom).max(1.);
    let phone = w < 680.;
    let p = Palette::new(s.device.theme.is_dark(cx.system_dark()));
    let settings = s.settings_cursor.is_some();
    let day = s.agenda_day();
    let aside = if s.panel == Panel::Day {
        0.
    } else if settings && w >= 880. {
        (w * 0.24).clamp(290., 378.)
    } else if w >= 1030. && s.side && day.is_some() {
        (w * 0.31).clamp(295., 412.)
    } else if w >= 1030. && s.side {
        (w * 0.24).clamp(265., 378.)
    } else {
        0.
    };
    let l = Layout {
        p,
        w,
        h,
        main: w - aside,
        aside,
        phone,
        touch: phone || cx.touch_controls() || cx.hover_none(),
    };
    let mut workspace = row()
        .key(format!("surface-{:?}", s.screen))
        .w_full()
        .grow(1.)
        .min_h(0.)
        .shrink();
    let detached = s.screen == Screen::Compose && s.detached && !phone;
    let main = match s.screen {
        Screen::Compose if detached => inbox::list(s, l),
        Screen::Reader => reading::reader(s, l),
        Screen::Compose => reading::compose(s, l),
        Screen::List if s.folder == Folder::Calendar => calendar::week(s, l),
        Screen::List => inbox::list(s, l),
    };
    workspace = workspace.child(main.w(0.).grow(1.).min_w(0.).h_full());
    if aside > 0. {
        workspace = workspace
            .child(el().w(1.).h_full().fill(p.rule))
            .child(if settings {
                settings_sidebar(s, l)
            } else if let Some(day) = day {
                calendar::sidebar(s, l, day)
            } else {
                context(s, l)
            })
    }
    let mut app = col()
        .key("workspace")
        // The persistent parent controls page and dialog fades. The spring also covers tab colors.
        .instant_changes()
        .motion(rune::Spring::NONE)
        .size(w, h)
        .fill(p.bg)
        .child(workspace);
    if phone && !cfg!(target_os = "ios") {
        app = app.child(rule(p)).child(mobile(s, l))
    }
    if detached {
        if s.panel == Panel::None {
            app = app.child(backdrop(l));
        }
        let width = (w - 48.).min(760.);
        let height = (h - 48.).min(720.);
        let draft = reading::compose(
            s,
            Layout {
                w: width,
                main: width,
                h: height,
                aside: 0.,
                ..l
            },
        );
        app = app.child(
            col()
                .key("detached-editor")
                .role("dialog")
                .label("Separate draft")
                .absolute(w - width - 24., h - height - 24.)
                .size(width, height)
                .fill(p.bg)
                .radius(12.)
                .border(1., p.rule)
                .shadow(15., 45., gray(0).alpha(0.20))
                .modal_tx(true, |s: &mut State, _| s.back())
                .child(draft.w_full().h_full()),
        );
    }
    if settings && aside == 0. && s.panel != Panel::Search {
        let width = w.min(378.);
        let drawer = settings_sidebar(
            s,
            Layout {
                aside: width + 1.,
                ..l
            },
        )
        .absolute(w - width, 0.)
        .h(h)
        .shadow(6., 24., gray(0).alpha(0.1));
        app = app.child(drawer)
    }
    if s.panel != Panel::None {
        app = app.child(panels::overlay(s, l))
    } else if s.screen == Screen::Compose
        && let Some(field) = s.editor.recipients.field
    {
        app = app.child(reading::suggestions(s, l, field))
    }
    s.attachment_images.finish_frame();
    s.pdf.finish_frame();
    if !s.notice.is_empty() {
        let clearance =
            if cfg!(target_os = "ios") && s.screen == Screen::Reader && s.panel == Panel::None {
                reading::controls_inset(l) + 38.
            } else if phone {
                116.
            } else {
                94.
            };
        let mut toast = row()
            .key("notice")
            .absolute(if phone { 12. } else { 28. }, (h - clearance).max(0.))
            .max_w((w - 24.).min(480.))
            .h(46.)
            .px(14.)
            .gap(12.)
            .center_y()
            .fill(p.bg)
            .border(1., p.rule)
            .radius(7.)
            .shadow(5., 20., gray(0).alpha(0.16))
            .child(line(&s.notice, 13., REGULAR, p.ink));
        if s.screen!=Screen::Compose && (!s.undo.is_empty()||s.mail.queue.iter().any(|p|matches!(&p.op,crate::mail::Operation::Deliver{draft,..} if draft.hold_until>crate::mail::now()))) && s.panel == Panel::None {
            toast = toast.child(link("undo", "Undo", p, Command::Undo))
        }
        app = app.child(
            toast.child(
                button("dismiss", "Dismiss", p)
                    .size(22., 22.)
                    .child(icon(&CLOSE, 14.).color(p.soft))
                    .on_press(|s: &mut State| s.notice.clear()),
            ),
        );
    }
    let mut root = col().key("iridium").w_full().h_full().fill(p.bg);
    if titlebar > 0. {
        root = root.child(el().key("titlebar").w_full().h(titlebar).window_drag());
    }
    root.child(app.absolute(left, top))
}

fn mobile(s: &State, l: Layout) -> El {
    let p = l.p;
    let mut bar = row().w_full().h(54.).center_y().px(8.).fill(p.side);
    let actions = match s.screen {
        Screen::Compose => vec![
            ("Draft", &MAIL, Command::Save),
            ("Attach", &CLIP, Command::Attach),
            ("Snippet", &BRACES, Command::Show(Panel::Snippets)),
            ("Send later", &CLOCK, Command::Show(Panel::Schedule)),
            ("Send", &CHECK, Command::Send(false)),
        ],
        Screen::Reader => vec![
            ("Back", &BACK, Command::Back),
            ("Done", &CHECK, Command::Act(Action::Done)),
            ("Remind", &CLOCK, Command::Show(Panel::Remind)),
            ("Reply", &REPLY, Command::Compose("all")),
            ("More", &BOLT, Command::Show(Panel::Commands)),
        ],
        _ => vec![
            ("Mail", &MAIL, Command::Go(Folder::Important)),
            ("Calendar", &CALENDAR, Command::Go(Folder::Calendar)),
            ("Compose", &COMPOSE, Command::Compose("new")),
            ("Command", &MARK, Command::Show(Panel::Commands)),
            ("Settings", &GEAR, Command::Settings),
        ],
    };
    for (name, g, c) in actions {
        bar = bar.child(
            button(&format!("bottom-{name}"), name, p)
                .w(0.)
                .grow(1.)
                .h(48.)
                .child(
                    col()
                        .center()
                        .gap(3.)
                        .child(icon(g, 19.).color(p.ink))
                        .child(label(name, 10., REGULAR, p.muted)),
                )
                .on_press(move |s: &mut State, tx: &mut Tx| s.run(c, tx)),
        );
    }
    bar
}

fn settings_sidebar(s: &State, l: Layout) -> El {
    let p = l.p;
    let pad = if l.aside < 320. { 14. } else { 23. };
    let mut entries = scroll("settings-list");
    let mut previous = "";
    for (i, (group, cmd, name, hint)) in s.settings().into_iter().enumerate() {
        if group != previous {
            if i != 0 {
                entries = entries.child(el().h(15.));
            }
            if !group.is_empty() {
                entries = entries.child(
                    row()
                        .h(25.)
                        .center_y()
                        .px(11.)
                        .child(label(group, 12.5, MEDIUM, p.ink)),
                );
            }
            previous = group;
        }
        let switch = matches!(
            cmd,
            Command::DeliveryTracking
                | Command::Side
                | Command::Set("images" | "empty" | "spelling" | "complete" | "correct")
        );
        let mut item = button(&format!("setting-{i}"), name, p)
            .h(if l.touch { 40. } else { 25. })
            .w_full()
            .px(11.)
            .gap(5.)
            .child(line(
                name,
                if l.touch { 14. } else { 12.5 },
                REGULAR,
                p.muted,
            ))
            .child(spacer());
        if switch {
            let on = hint == "On";
            if matches!(cmd, Command::Set("images")) {
                item = item
                    .help("Senders can detect when you open a message through a unique image URL.");
            }
            item = item.label(format!("{name}, {hint}")).child(
                el().size(30., 16.)
                    .radius(8.)
                    .fill(if on { p.ink } else { p.soft })
                    .child(
                        el().absolute(if on { 16. } else { 2. }, 2.)
                            .size(12., 12.)
                            .radius(6.)
                            .fill(p.bg),
                    ),
            );
        } else if matches!(cmd, Command::Set("undo") | Command::Theme) {
            item = item
                .label(format!("{name}, {hint}"))
                .child(label(hint, 12., REGULAR, p.muted));
        }
        entries = entries.child(item.on_press(move |s: &mut State, tx: &mut Tx| {
            s.settings_cursor = Some(i);
            s.run(cmd, tx);
        }));
    }
    let mut panel = col()
        .key("settings-sidebar")
        .role("region")
        .label("Settings")
        .w(l.aside - 1.)
        .h_full()
        .fill(p.side)
        .px(pad)
        .py(9.)
        .child(
            row()
                .w_full()
                .h(59.)
                .center_y()
                .px(11.)
                .child(label("Settings", 16., REGULAR, p.ink))
                .child(spacer())
                .child(glyph(
                    "settings-close",
                    "Close settings",
                    &CLOSE,
                    p,
                    Command::Settings,
                )),
        )
        .child(entries)
        .child(rule(p));
    if !s.net.error.is_empty() {
        panel = panel.child(label(&s.net.error, 12., REGULAR, p.muted).wrap())
    }
    panel.child(side_footer(s, p).h(48.))
}

fn context(s: &State, l: Layout) -> El {
    let p = l.p;
    let mut panel = col()
        .key("context")
        .w(l.aside - 1.)
        .h_full()
        .fill(p.side)
        .px(25.)
        .py(18.);
    let mut content = scroll("context-content").gap(14.);
    if s.folder == Folder::Calendar && s.screen == Screen::List {
        content = content.child(calendar::month(s, l))
    } else if let (name, email) = contact(s)
        && (s.screen != Screen::List || !email.is_empty())
    {
        let mut heading = row().w_full().h(42.).center_y().child(
            line(
                if name.is_empty() { "Contact" } else { &name },
                16.,
                REGULAR,
                p.ink,
            )
            .grow(1.),
        );
        if s.screen == Screen::List {
            heading = heading.child(
                button("recent-opens", "Recent Opens", p)
                    .size(30., 30.)
                    .child(icon(&EYE, 16.).color(p.soft))
                    .on_press(|s: &mut State| s.sidebar_thread = None),
            );
        }
        content = content.child(heading);
        if !email.is_empty() {
            content = content
                .child(
                    line(&email, 12.5, MEDIUM, p.ink)
                        .key("contact-email")
                        .w_full(),
                )
                .child(el().h(1.))
                .child(
                    row()
                        .center_y()
                        .gap(7.)
                        .child(icon(&MAIL, 15.).color(p.soft))
                        .child(label("Mail", 13., MEDIUM, p.ink)),
                );
            let mut related = col().w_full().gap(10.);
            for t in s
                .mail
                .threads
                .iter()
                .filter(|t| t.messages.iter().any(|m| m.involves(&email)))
                .take(8)
            {
                let id = t.id.clone();
                let subject = &t.last().subject;
                related = related.child(
                    line(
                        if subject.is_empty() {
                            "(no subject)"
                        } else {
                            subject
                        },
                        12.,
                        REGULAR,
                        p.muted,
                    )
                    .w_full()
                    .hover_fill(p.selected)
                    .key(format!("related-{id}"))
                    .on_press(move |s: &mut State| s.open_id(id.clone())),
                );
            }
            content = content.child(related);
            if let Some((_, domain)) = email.rsplit_once('@') {
                content = content.child(
                    row()
                        .key("contact-domain")
                        .w_full()
                        .center_y()
                        .gap(8.)
                        .h(40.)
                        .child(icon(&LINK, 16.).color(p.soft))
                        .child(line(domain, 12.5, MEDIUM, p.ink)),
                );
            }
        } else {
            content = content.child(
                label(
                    "Enter a recipient to see related mail.",
                    13.,
                    REGULAR,
                    p.muted,
                )
                .wrap(),
            )
        }
    } else {
        content = content.child(
            row()
                .h(42.)
                .center_y()
                .child(label("Recent Opens", 16., MEDIUM, p.ink))
                .child(spacer())
                .child(glyph(
                    "hide-side",
                    "Hide side panel",
                    &PANEL,
                    p,
                    Command::Side,
                )),
        );
        if s.mail.features.opens.is_empty() {
            content = content.child(
                label(
                    "Messages you send with read status appear here when someone opens them.",
                    13.,
                    REGULAR,
                    p.muted,
                )
                .wrap(),
            )
        }
        for (i, hit) in s.mail.features.opens.iter().take(14).enumerate() {
            let target = hit.clone();
            let subject = s.thread_for_hit(hit).map_or_else(
                || {
                    if hit.clicked {
                        "Link clicked"
                    } else {
                        "Message opened"
                    }
                },
                |t| t.last().subject.as_str(),
            );
            content = content.child(
                col()
                    .key(format!("open-{i}"))
                    .gap(3.)
                    .w_full()
                    .hover_fill(p.selected)
                    .child(
                        row()
                            .center_y()
                            .gap(6.)
                            .child(line(&hit.recipient, 12., REGULAR, p.ink))
                            .child(label(age(hit.at), 11., REGULAR, p.muted)),
                    )
                    .child(line(subject, 12., REGULAR, p.muted))
                    .on_press(move |s: &mut State| s.open_hit(&target)),
            );
        }
    }
    panel = panel.child(content);
    if !s.net.error.is_empty() {
        panel = panel.child(label(&s.net.error, 12., REGULAR, p.muted).wrap())
    }
    panel.child(side_footer(s, p))
}
fn side_footer(s: &State, p: Palette) -> El {
    let status = if s.sample() {
        "Demo mailbox"
    } else if s.net.loading {
        "Loading…"
    } else if !s.mail.queue.is_empty() {
        "Changes pending"
    } else if s.net.busy {
        "Syncing…"
    } else {
        s.email()
    };
    row()
        .w_full()
        .h(36.)
        .gap(2.)
        .center_y()
        .child(
            button("accounts", "Accounts", p)
                .h(30.)
                .gap(6.)
                .shrink()
                .min_w(0.)
                .child(icon(&USER, 14.).color(p.muted))
                .child(line(status, 12., REGULAR, p.muted))
                .on_press(|s: &mut State| s.show(Panel::Accounts)),
        )
        .child(spacer())
        .child(glyph(
            "help",
            "Keyboard shortcuts",
            &HELP,
            p,
            Command::Show(Panel::Shortcuts),
        ))
        .child(glyph(
            "agenda",
            "Calendar",
            &CALENDAR,
            p,
            Command::Go(Folder::Calendar),
        ))
        .child(
            glyph("settings", "Settings", &GEAR, p, Command::Settings).fill(
                if s.settings_cursor.is_some() {
                    p.selected
                } else {
                    p.side
                },
            ),
        )
}
fn sidebar_message(s: &State) -> Option<&Letter> {
    if s.screen == Screen::List {
        let id = s.sidebar_thread.as_ref()?;
        return s
            .mail
            .threads
            .iter()
            .find(|t| t.id == *id)
            .map(Thread::last);
    }
    let t = s.current()?;
    Some(t.messages.get(s.message).unwrap_or_else(|| t.last()))
}
fn known_sender<'a>(s: &'a State, email: &str) -> Option<&'a str> {
    s.mail
        .threads
        .iter()
        .flat_map(|t| &t.messages)
        .find_map(|m| {
            let (name, address) = m.from.split_once('<')?;
            let name = name.trim().trim_matches('"');
            (!name.is_empty() && address.trim_end_matches('>').eq_ignore_ascii_case(email))
                .then_some(name)
        })
}
pub(super) fn contact(s: &State) -> (String, String) {
    let header = if s.screen == Screen::Compose {
        &s.editor.to.text[..]
    } else if let Some(m) = sidebar_message(s) {
        if m.sent || m.draft { &m.to } else { &m.from }
    } else {
        return (String::new(), String::new());
    };
    let Some(email) = crate::mime::addresses(header).into_iter().next() else {
        return (String::new(), String::new());
    };
    let display = |header: &str| {
        let (name, _) = header.split_once('<')?;
        let name = name.trim().trim_matches('"');
        (!name.is_empty() && !name.contains('@')).then(|| name.to_owned())
    };
    let name = display(header)
        .or_else(|| known_sender(s, &email).map(str::to_owned))
        .unwrap_or_else(|| email.clone());
    (name, email)
}
