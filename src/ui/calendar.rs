use super::*;
use chrono::{Datelike, Duration, Timelike};
mod day;
mod details;
pub(super) use day::sidebar;
pub(super) use details::popover;

fn paint(e: &Event) -> (Color, Color) {
    let rgb = u32::from_str_radix(e.color.trim_start_matches('#'), 16).unwrap_or(0x4285f4);
    let [_, r, g, b] = rgb.to_be_bytes();
    let light = 299 * r as u32 + 587 * g as u32 + 114 * b as u32 > 151000;
    (
        Color::srgb_u8(r, g, b),
        gray(if light { 22 } else { LIGHT }),
    )
}
fn event_button(s: &State, i: usize, key: String, p: Palette) -> El {
    let e = &s.mail.events[i];
    let (bg, ink) = paint(e);
    let selected = s.panel == Panel::Event && s.event_anchor == key;
    let mut item = button(&key, &e.title, p)
        .radius(4.)
        .fill(bg)
        .hover_fill(bg.alpha(0.85))
        .press_fill(bg);
    if selected {
        item = item.border(2., ink).shadow(0., 9., bg.alpha(0.6));
    }
    item.on_press(move |s: &mut State| {
        if selected {
            s.back();
            return;
        }
        s.event = i;
        s.agenda.popover = None;
        s.event_anchor = key.clone();
        s.event_id = s.mail.events[i].id.clone();
        s.show(Panel::Event)
    })
}

fn shift(s: &mut State, d: i64) {
    if let Some(day) = &mut s.day {
        *day = if d == 0 { 0 } else { *day + d };
    } else if d == 0 {
        s.week = 0
    } else {
        s.week += d
    }
    s.request_folder()
}
pub fn week(s: &State, l: Layout) -> El {
    let p = l.p;
    let start = s.week_start();
    let end = s.week_end();
    let now_local = Local::now();
    let zone = zone_label(now_local);
    let red = Color::srgb_u8(246, 75, 87);
    let mut header = row().h(68.).w_full().center_y().gap(9.).px(14.);
    if !l.phone {
        header = header.child(drawer::trigger(l));
    }
    let header = header
        .child(
            button("today", "Today", p)
                .px(12.)
                .h(30.)
                .border(1., p.rule)
                .child(label("TODAY", 11., MEDIUM, p.ink))
                .on_press(|s: &mut State| shift(s, 0)),
        )
        .child(
            button("prev-week", "Previous week", p)
                .size(32., 36.)
                .child(icon(&LEFT, 14.).color(p.muted))
                .on_press(|s: &mut State| shift(s, -1)),
        )
        .child(
            button("next-week", "Next week", p)
                .size(32., 36.)
                .child(icon(&RIGHT, 14.).color(p.muted))
                .on_press(|s: &mut State| shift(s, 1)),
        )
        .child(line(
            stamp(
                if s.day.is_some() {
                    start
                } else {
                    start + 3 * 86400
                },
                "%B %Y",
            ),
            19.,
            MEDIUM,
            p.ink,
        ));
    let mut shell = col().child(header).on_press(|s: &mut State| {
        if s.panel == Panel::Event {
            s.back();
        }
    });
    if l.phone && s.day.is_none() {
        let mut agenda = scroll("agenda").px(16.).gap(8.);
        agenda = agenda.child(label(zone, 12., REGULAR, p.muted).key("time-zone"));
        for day in 0..7 {
            let d = start + day * 86400 + 43200;
            let mut today = stamp(d, "%F") == stamp(now_local.timestamp(), "%F");
            let marker = || {
                row()
                    .key("current-time")
                    .w_full()
                    .center_y()
                    .gap(6.)
                    .child(label(
                        stamp(now_local.timestamp(), "%-I:%M %p"),
                        11.,
                        REGULAR,
                        red,
                    ))
                    .child(el().h(2.).grow(1.).fill(red))
            };
            agenda = agenda.child(label(stamp(d, "%A, %B %-d"), 15., MEDIUM, p.ink).h(34.));
            for (i, e) in s.mail.events.iter().enumerate().filter(|(_, e)| {
                if e.all_day {
                    e.start <= d && e.end > d
                } else {
                    stamp(e.start, "%F") == stamp(d, "%F")
                }
            }) {
                let (_, ink) = paint(e);
                if today && !e.all_day && e.start > now_local.timestamp() {
                    agenda = agenda.child(marker());
                    today = false;
                }
                let key = if e.all_day {
                    format!("all-day-{i}-{day}")
                } else {
                    format!("event-{i}")
                };
                agenda = agenda.child(
                    event_button(s, i, key, p)
                        .w_full()
                        .h(52.)
                        .px(10.)
                        .gap(14.)
                        .child(label(
                            if e.all_day {
                                "All day".into()
                            } else {
                                stamp(e.start, "%-I:%M %p")
                            },
                            12.,
                            REGULAR,
                            ink,
                        ))
                        .child(line(&e.title, 14., REGULAR, ink))
                        .child(spacer()),
                );
            }
            if today {
                agenda = agenda.child(marker());
            }
            agenda = agenda.child(rule(p));
        }
        return shell.child(agenda);
    }
    let gutter = 65.;
    let count = if s.day.is_some() { 1 } else { 7 };
    let width = (l.main - gutter - 2.) / count as f32;
    let mut days = row().h(55.).center_y().child(
        el().w(gutter)
            .center()
            .child(label(zone, 12., REGULAR, p.muted).key("time-zone")),
    );
    for day in 0..count {
        let d = start + day * 86400 + 43200;
        days = days.child(
            el().w(width).center_y().child(
                el().px(9.)
                    .h(25.)
                    .center()
                    .radius(4.)
                    .fill(if stamp(d, "%F") == stamp(now(), "%F") {
                        p.selected
                    } else {
                        p.bg
                    })
                    .child(label(stamp(d, "%a %-d"), 13., REGULAR, p.ink)),
            ),
        );
    }
    shell = shell.child(days);
    if s.mail.events.iter().any(|e| e.all_day) {
        let mut all_day = row()
            .w_full()
            .child(label("All day", 11., REGULAR, p.muted).w(gutter).px(10.));
        for day in 0..count {
            let noon = start + day * 86400 + 43200;
            let mut events = col().w(width).px(2.).gap(2.);
            for (i, e) in s
                .mail
                .events
                .iter()
                .enumerate()
                .filter(|(_, e)| e.all_day && e.start <= noon && e.end > noon)
            {
                events = events.child(
                    event_button(s, i, format!("all-day-{i}-{day}"), p)
                        .h(25.)
                        .w_full()
                        .px(4.)
                        .child(line(&e.title, 11., REGULAR, paint(e).1)),
                );
            }
            all_day = all_day.child(events);
        }
        shell = shell.child(all_day.max_h(90.).scroll(ScrollSpec {
            stick_bottom: false,
        }));
    }
    let row_h = ((l.h - 140.) / 17.).max(38.);
    let mut grid = col().w_full().h(row_h * 24.);
    for ix in 0..24 {
        let hour = ix;
        let mut r = row().h(row_h).child(el().w(gutter)).child(
            row()
                .absolute(0., if ix == 0 { 0. } else { -8. })
                .h(16.)
                .w(gutter)
                .center_y()
                .child(spacer())
                .child(label(
                    format!(
                        "{} {}",
                        (hour + 11) % 12 + 1,
                        if hour >= 12 { "pm" } else { "am" }
                    ),
                    11.,
                    REGULAR,
                    p.muted,
                ))
                .child(el().w(8.)),
        );
        for _ in 0..count {
            r = r.child(
                col()
                    .w(width)
                    .h(row_h)
                    .child(rule(p))
                    .child(el().w(1.).grow(1.).fill(p.rule)),
            )
        }
        grid = grid.child(r);
    }
    for (i, e) in s.mail.events.iter().enumerate() {
        if e.all_day || e.start < start || e.start >= end {
            continue;
        }
        let Some(dt) = DateTime::from_timestamp(e.start, 0).map(|d| d.with_timezone(&Local)) else {
            continue;
        };
        let day = if count == 1 {
            0.
        } else {
            dt.weekday().num_days_from_sunday() as f32
        };
        let hour = dt.hour() as f32 + dt.minute() as f32 / 60.;
        let h = (((e.end - e.start) as f32 / 3600.) * row_h).clamp(22., row_h * 24.);
        let (_, ink) = paint(e);
        grid = grid.child(
            event_button(s, i, format!("event-{i}"), p)
                .absolute(gutter + day * width + 2., hour * row_h + 1.)
                .size(width - 4., h - 2.)
                .radius(4.)
                .px(5.)
                .child(line(&e.title, 11.5, MEDIUM, ink))
                .child(spacer()),
        );
    }
    if (start..end).contains(&now_local.timestamp()) {
        let day = if count == 1 {
            0.
        } else {
            now_local.weekday().num_days_from_sunday() as f32
        };
        let y = (now_local.hour() as f32 + now_local.minute() as f32 / 60.) * row_h;
        grid = grid.child(
            el().key("current-time")
                .absolute(gutter + day * width, y - 1.)
                .size(width, 2.)
                .fill(red)
                .child(el().absolute(-3., -3.).size(8., 8.).radius(4.).fill(red)),
        );
    }
    let initial = if (start..end).contains(&now_local.timestamp()) {
        let hour = now_local.hour() as f32;
        if hour < 6. {
            0.
        } else if hour >= 21. {
            9.
        } else {
            5.
        }
    } else {
        5.
    };
    shell.child(
        scroll("week")
            .on_mount(move |_: &mut State, tx: &mut Tx| tx.scroll_to_y("week", row_h * initial))
            .child(grid),
    )
}

pub fn month(s: &State, l: Layout) -> El {
    let p = l.p;
    let date = DateTime::from_timestamp(s.week_start() + 3 * 86400, 0)
        .unwrap()
        .with_timezone(&Local)
        .date_naive();
    let first = date.with_day(1).unwrap();
    let start = first - Duration::days(first.weekday().num_days_from_sunday().into());
    let mut pane = col()
        .gap(5.)
        .w_full()
        .child(label(first.format("%B %Y").to_string(), 16., MEDIUM, p.ink).h(47.));
    let mut names = row().h(26.).w_full();
    for n in ["S", "M", "T", "W", "T", "F", "S"] {
        names = names.child(
            el().w(0.)
                .grow(1.)
                .center()
                .child(label(n, 11., REGULAR, p.muted)),
        )
    }
    pane = pane.child(names);
    for r in 0..6 {
        let mut week = row().h(28.).w_full();
        for c in 0..7 {
            let day = start + Duration::days(r * 7 + c);
            let today = day == Local::now().date_naive();
            week = week.child(
                el().w(0.).grow(1.).center().child(
                    el().size(25., 25.)
                        .center()
                        .radius(14.)
                        .fill(if today { p.ink } else { p.side })
                        .child(label(
                            day.day().to_string(),
                            12.,
                            REGULAR,
                            if today {
                                p.bg
                            } else if day.month() == first.month() {
                                p.ink
                            } else {
                                p.soft
                            },
                        )),
                ),
            );
        }
        pane = pane.child(week);
    }
    pane.child(el().h(20.))
        .child(rule(p))
        .child(label("Calendars", 14., MEDIUM, p.ink).h(35.))
        .child(line(s.email(), 12., REGULAR, p.muted))
}
