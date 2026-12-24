use super::*;
use crate::agenda::Day;
use chrono::TimeZone;

fn hour(at: i64) -> f32 {
    Local
        .timestamp_opt(at, 0)
        .single()
        .map_or(0., |t| t.hour() as f32 + t.minute() as f32 / 60.)
}

struct Slot<'a> {
    event: &'a Event,
    top: f32,
    bottom: f32,
    lane: usize,
    lanes: usize,
    highlight: bool,
}

// Assign columns per connected group of overlapping events. A later, unrelated
// meeting gets the entire width even if the morning had concurrent meetings.
fn columns(slots: &mut [Slot<'_>]) {
    slots.sort_by(|a, b| a.top.total_cmp(&b.top));
    let mut ends = vec![];
    let mut first = 0;
    let mut last = 0.;
    for i in 0..slots.len() {
        if slots[i].top >= last {
            for prev in &mut slots[first..i] {
                prev.lanes = ends.len();
            }
            ends.clear();
            first = i;
        }
        let item = &mut slots[i];
        last = last.max(item.bottom);
        let lane = ends
            .iter()
            .position(|end| *end <= item.top)
            .unwrap_or(ends.len());
        item.lane = lane;
        if lane == ends.len() {
            ends.push(item.bottom);
        } else {
            ends[lane] = item.bottom;
        }
    }
    for prev in &mut slots[first..] {
        prev.lanes = ends.len();
    }
}

fn tile(s: &State, slot: &Slot<'_>, key: String, p: Palette) -> El {
    let event = slot.event;
    let preview = event.color.is_empty() && p.dark;
    let (color, ink) = if preview {
        (Color::srgb_u8(10, 70, 106), Color::srgb_u8(190, 228, 250))
    } else {
        paint(event)
    };
    let height = slot.bottom - slot.top;
    let selected = s.agenda.popover.is_some() && s.event_anchor == key;
    let mut content = col()
        .w_full()
        .gap(2.)
        .child(line(&event.title, 11.8, MEDIUM, ink));
    if height > 37. && !event.all_day {
        content = content.child(line(
            format!(
                "{} – {}",
                stamp(event.start, "%-I:%M"),
                stamp(event.end, "%-I:%M %p")
            ),
            11.,
            REGULAR,
            ink,
        ));
    }
    let mut button = col()
        .key(&key)
        .role("button")
        .label(&event.title)
        .focusable(true)
        .fill(color)
        .hover_fill(color.alpha(0.87))
        .radius(4.)
        .h(height)
        .px(6.)
        .pt(if height > 26. { 5. } else { 2. })
        .child(content);
    if slot.highlight || selected {
        let glow = if preview {
            Color::srgb_u8(109, 201, 244)
        } else {
            color
        };
        button = button.border(1., p.bg).shadow(0., 9., glow.alpha(0.62));
    }
    let event = event.clone();
    button.on_press(move |s: &mut State| {
        if selected {
            s.back();
            return;
        }
        s.event_id.clone_from(&event.id);
        s.event_anchor.clone_from(&key);
        s.agenda.popover = Some(event.clone());
        if s.panel != Panel::Day {
            s.show(Panel::Event);
        }
    })
}

pub(in crate::ui) fn sidebar(s: &State, l: Layout, day: Day<'_>) -> El {
    let p = l.p;
    let date = day.date;
    let origin = day.origin;
    let dt = Local
        .timestamp_opt(day.start + 43200, 0)
        .single()
        .unwrap_or_else(Local::now);
    let pad = if l.aside < 335. { 12. } else { 20. };
    let width = l.aside - 1. - pad * 2.;
    let gutter = 49.;
    let lane_width = width - gutter;
    let mut header = row().w_full().h(70.).pl(14.).center_y().gap(3.).child(
        label(dt.format("%a, %b %-d").to_string(), 16., REGULAR, p.ink)
            .key("agenda-date")
            .mr(10.),
    );
    for (key, name, to, glyph) in [
        ("agenda-prev", "Previous day", date.pred_opt(), &LEFT),
        ("agenda-next", "Next day", date.succ_opt(), &RIGHT),
    ] {
        header = header.child(
            button(key, name, p)
                .size(29., 30.)
                .child(icon(glyph, 14.).color(p.soft))
                .on_press(move |s: &mut State| {
                    if s.panel == Panel::Event {
                        s.back();
                    }
                    s.agenda.popover = None;
                    s.agenda.browse = to.map(|day| (origin, day));
                }),
        );
    }
    if s.panel == Panel::Day {
        header = header.child(spacer()).child(
            button("agenda-close", "Close calendar", p)
                .size(30., 30.)
                .child(icon(&CLOSE, 14.).color(p.muted))
                .on_press(|s: &mut State| {
                    s.agenda.popover = None;
                    s.back();
                }),
        );
    } else if date != origin {
        header = header.child(spacer()).child(
            button("agenda-return", "Return to selected day", p)
                .size(30., 30.)
                .child(icon(&CALENDAR, 14.).color(p.muted))
                .on_press(|s: &mut State| {
                    if s.panel == Panel::Event {
                        s.back();
                    }
                    s.agenda.browse = None;
                }),
        );
    }
    let mut pane = col()
        .key("day-sidebar")
        .w(l.aside - 1.)
        .h_full()
        .px(pad)
        .fill(p.side)
        .child(header)
        .child(rule(p));
    if s.agenda.date == Some(date) && s.agenda.failed {
        pane = pane.child(
            button("agenda-retry", "Retry calendar", p)
                .w_full()
                .h(32.)
                .child(line("Calendar unavailable. Retry", 12., REGULAR, p.muted))
                .on_press(move |s: &mut State| s.request_day(date)),
        );
    }
    let within = |e: &Event| e.start < day.end && e.end.max(e.start + 1) > day.start;
    let preview = day.invite.map(|invite| &invite.event).filter(|e| within(e));
    let mut entries: Vec<(&Event, bool)> = s
        .day_events(date)
        .iter()
        .filter(|e| within(e))
        .filter(|e| preview.is_none_or(|v| !e.same_occurrence(v)))
        .map(|e| (e, false))
        .collect();
    if let Some(event) = preview {
        // The preview is local, including for canceled invitations absent from Google.
        let shown = day
            .invite
            .and_then(|inv| s.matching_event(inv))
            .unwrap_or(event);
        entries.push((shown, true));
    }
    let mut all = col().w(lane_width).px(2.).gap(2.);
    let mut count = 0;
    for &(event, highlight) in entries.iter().filter(|(e, _)| e.all_day) {
        let slot = Slot {
            event,
            top: 0.,
            bottom: 22.,
            lane: 0,
            lanes: 1,
            highlight,
        };
        all = all.child(tile(s, &slot, format!("agenda-all-{count}"), p).w_full());
        count += 1;
    }
    let band_h = (count as f32 * 24. + 4.).clamp(28., 100.);
    let band = row()
        .w_full()
        .h(band_h)
        .center_y()
        .child(
            line(zone_label(dt), 11., REGULAR, p.muted)
                .key("agenda-zone")
                .align(rune::Align::End)
                .w(gutter)
                .pr(6.),
        )
        .child(all.max_h(band_h).scroll(ScrollSpec {
            stick_bottom: false,
        }));
    pane = pane.child(band).child(rule(p));
    let step = 44.;
    let visible = ((l.h - 70. - band_h - 52.) / step).max(1.);
    let mut grid = col().w(width).h(step * 24.);
    for h in 0..24 {
        let clock = format!("{} {}", (h + 11) % 12 + 1, if h < 12 { "am" } else { "pm" });
        grid = grid.child(
            row()
                .h(step)
                .w_full()
                .child(
                    label(clock, 11.5, REGULAR, p.soft)
                        .align(rune::Align::End)
                        .absolute(0., if h == 0 { 0. } else { -8. })
                        .w(gutter - 6.)
                        .h(16.),
                )
                .child(el().w(gutter))
                .child(el().w(1.).fill(p.rule))
                .child(rule(p).w(lane_width - 2.))
                .child(el().w(1.).fill(p.rule)),
        );
    }
    let mut slots = entries
        .iter()
        .filter(|(e, _)| !e.all_day)
        .map(|&(event, highlight)| {
            let top = if event.start <= day.start {
                0.
            } else {
                hour(event.start) * step
            };
            let bottom = if event.end >= day.end {
                step * 24.
            } else {
                hour(event.end) * step
            };
            Slot {
                event,
                top: top.min(step * 24. - 21.),
                bottom: (bottom - 1.).max(top + 20.).min(step * 24.),
                lane: 0,
                lanes: 1,
                highlight,
            }
        })
        .collect::<Vec<_>>();
    columns(&mut slots);
    let time = now();
    let mut focus = if origin == date && day.invite.is_none_or(|i| !i.event.all_day) {
        hour(day.focus.unwrap_or(time))
    } else {
        9.
    };
    for (i, slot) in slots.iter().enumerate() {
        let w = lane_width / slot.lanes as f32;
        if slot.highlight {
            focus = (slot.top + slot.bottom) / 2. / step;
        }
        let key = if slot.highlight {
            "agenda-invite".into()
        } else {
            format!("agenda-event-{i}")
        };
        grid = grid.child(
            tile(s, slot, key, p)
                .absolute(gutter + slot.lane as f32 * w + 2., slot.top + 1.)
                .w((w - 4.).max(1.)),
        );
    }
    if day.invite.is_none()
        && origin == date
        && let Some(due) = day.focus
    {
        let blue = Color::srgb_u8(59, 148, 220);
        grid = grid.child(
            el().key("agenda-scheduled-time")
                .absolute(gutter, hour(due) * step)
                .h(2.)
                .w(lane_width)
                .fill(blue)
                .child(el().absolute(0., -3.).size(8., 8.).fill(blue).radius(4.)),
        );
    }
    if (day.start..day.end).contains(&time) {
        let red = Color::srgb_u8(246, 75, 87);
        grid = grid.child(
            el().key("agenda-now")
                .absolute(gutter, hour(time) * step - 1.)
                .h(2.)
                .w(lane_width)
                .fill(red)
                .child(el().absolute(0., -3.).size(8., 8.).fill(red).radius(4.)),
        );
    }
    let initial = (focus - visible * 0.5).clamp(0., (24. - visible).max(0.));
    let key = format!("day-scroll-{date}-{}", day.focus.unwrap_or_default() / 60);
    pane.child(
        scroll(&key)
            .on_mount(move |s: &mut State, tx: &mut Tx| {
                s.request_day(date);
                tx.scroll_to_y(&key, initial * step);
            })
            .child(grid),
    )
    .child(rule(p))
    .child(side_footer(s, p).h(48.))
}
