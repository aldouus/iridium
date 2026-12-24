use super::*;
#[cfg(target_arch = "wasm32")]
use wasm_bindgen_test::wasm_bindgen_test as test;

fn top(rt: &Runtime<State>, key: &str) -> f32 {
    rt.presented(key)
        .unwrap_or_else(|| panic!("Missing {key}"))
        .0[1]
}

fn hover(rt: &mut Runtime<State>, key: &str) {
    let (x, y) = rt.find(key).unwrap();
    rt.pointer_move(x, y);
    rt.frame(1. / 60.);
}

#[test]
fn checkboxes_only_appear_over_their_own_target_or_when_checked() {
    let mut rt = runtime((1440., 900.));
    let checkboxes = |rt: &Runtime<State>| {
        rt.elements()
            .into_iter()
            .filter_map(|e| {
                let key = e.key?.strip_prefix("checkbox-")?.parse::<usize>().unwrap();
                // Group hover changes the painted outline, not the base border color.
                let outline = rt.instances().iter().any(|p| {
                    p.border[3] > 0. && p.rect.iter().zip(e.rect).all(|(a, b)| (a - b).abs() < 1.)
                });
                (e.fill.a > 0. || outline).then_some(key)
            })
            .collect::<Vec<_>>()
    };
    assert!(checkboxes(&rt).is_empty());
    hover(&mut rt, "row-0");
    assert!(checkboxes(&rt).is_empty());
    hover(&mut rt, "select-1");
    assert_eq!(checkboxes(&rt), [1]);
    click(&mut rt, "select-1");
    hover(&mut rt, "row-3");
    assert_eq!(checkboxes(&rt), [1]);
    assert_eq!(rt.presented("status-2").unwrap().1, 1.);
    hover(&mut rt, "select-2");
    assert_eq!(checkboxes(&rt), [1, 2]);
    assert_eq!(rt.presented("status-2").unwrap().1, 0.);
    hover(&mut rt, "row-2");
    assert_eq!(checkboxes(&rt), [1]);
    assert_eq!(rt.presented("status-2").unwrap().1, 1.);
    shift_click(&mut rt, "select-4");
    hover(&mut rt, "row-5");
    assert_eq!(checkboxes(&rt), [1, 2, 3, 4]);
}

#[test]
fn desktop_cursor_moves_between_rows_in_80ms() {
    let mut rt = runtime((1440., 900.));
    for (key, from, to) in [(Key::Down, 0, 1), (Key::Up, 1, 0)] {
        let start = top(&rt, &format!("row-{from}"));
        let end = top(&rt, &format!("row-{to}"));
        rt.key(key.into());
        rt.frame(0.);
        assert_eq!(rt.state.cursor, to);
        assert_eq!(top(&rt, "mail-cursor"), start);
        rt.frame(0.04);
        let mid = top(&rt, "mail-cursor");
        assert!(
            (mid - (start + end) * 0.5).abs() < 1.,
            "cursor at {mid}, from {start} to {end}"
        );
        rt.frame(0.04);
        assert_eq!(top(&rt, "mail-cursor"), end);
    }
}

#[test]
fn done_moves_only_the_conversations_below_the_gap() {
    let mut rt = runtime((1440., 900.));
    press(&mut rt, Key::Down);
    rt.frame(0.25);
    let fixed = top(&rt, "conversation-0");
    let end = top(&rt, "conversation-1");
    let start = top(&rt, "conversation-2");
    rt.key(Key::Text("e".into()).into());
    rt.frame(0.);
    assert_eq!(rt.state.rows()[1], 2);
    assert_eq!(top(&rt, "conversation-2"), start);
    rt.frame(0.07);
    let mid = top(&rt, "conversation-2");
    assert!(
        end < mid && mid < start,
        "second row at {mid}, from {start} to {end}"
    );
    assert_eq!(top(&rt, "conversation-0"), fixed);
    assert_eq!(top(&rt, "conversation-3") - mid, start - end);
    rt.frame(0.25);
    assert_eq!(top(&rt, "conversation-2"), end);
    assert_eq!(top(&rt, "mail-cursor"), end);
}

#[test]
fn cursor_retargets_during_a_step_and_crosses_date_headings() {
    let mut rt = runtime((1440., 900.));
    rt.state.cursor = 5;
    rt.invalidate();
    rt.frame(0.);
    let start = top(&rt, "row-5");
    let end = top(&rt, "row-6");
    assert!(end - start > 35.);
    type_text(&mut rt, "j");
    rt.frame(0.02);
    let before = top(&rt, "mail-cursor");
    assert!(start < before && before < end);
    rt.key(Key::Text("k".into()).into());
    rt.frame(0.);
    assert!((top(&rt, "mail-cursor") - before).abs() < 1.);
    rt.frame(0.08);
    assert_eq!(top(&rt, "mail-cursor"), start);
    type_text(&mut rt, "jjj");
    rt.frame(0.08);
    assert_eq!(top(&rt, "mail-cursor"), top(&rt, "row-8"));
}

#[test]
fn bulk_done_closes_each_gap_and_keeps_clicks_on_the_moving_message() {
    let mut rt = runtime((1440., 900.));
    let first = top(&rt, "conversation-0");
    let third = top(&rt, "conversation-2");
    let fifth = top(&rt, "conversation-4");
    click(&mut rt, "select-0");
    click(&mut rt, "select-2");
    click(&mut rt, "bulk-Done");
    rt.frame(0.045);
    let one = top(&rt, "conversation-1");
    let four = top(&rt, "conversation-4");
    assert!(one > first && one < third, "row 1 at {one}");
    assert!(four > third && four < fifth, "row 4 at {four}");
    // A synthetic click by key would settle the entire animation before pressing.
    let (x, y) = rt.find("row-2").unwrap();
    rt.pointer_move(x, y);
    rt.pointer_down(x, y);
    rt.pointer_up(x, y);
    rt.frame(0.);
    assert_eq!(rt.state.active, "4");
    assert_immediate(&rt, "letter-0");
}

#[test]
fn touch_and_reduced_motion_skip_desktop_list_motion() {
    for width in [390., 1440.] {
        let mut rt = runtime((width, 900.));
        if width > 1000. {
            rt.set_system_reduced_motion(true);
            rt.frame(0.);
        }
        let y = top(&rt, "row-1");
        press(&mut rt, Key::Down);
        assert_eq!(top(&rt, "mail-cursor"), y);
        type_text(&mut rt, "e");
        assert_eq!(top(&rt, "conversation-2"), y);
        assert_eq!(top(&rt, "mail-cursor"), y);
    }
}

#[test]
fn changing_the_filter_replaces_the_list_immediately() {
    let mut rt = runtime((1440., 900.));
    let start = top(&rt, "row-0");
    press(&mut rt, Key::Down);
    chord(&mut rt, Key::Text("S".into()), false, true);
    assert_eq!(rt.state.filter, Filter::Starred);
    assert_eq!(top(&rt, "conversation-2"), start);
    assert_eq!(top(&rt, "mail-cursor"), start);
}

#[test]
fn done_keeps_the_date_heading_in_place() {
    let mut rt = runtime((1440., 900.));
    rt.state.cursor = 6;
    rt.invalidate();
    rt.frame(0.);
    let heading = |rt: &Runtime<State>| {
        rt.elements()
            .into_iter()
            .find(|e| e.text.as_deref() == Some("Last 7 days") && !e.exiting)
            .unwrap()
            .rect[1]
    };
    let heading_y = heading(&rt);
    let end = top(&rt, "row-6");
    let start = top(&rt, "row-7");
    click(&mut rt, "done");
    let mut y = start;
    for _ in 0..20 {
        assert_eq!(heading(&rt), heading_y);
        let current = top(&rt, "row-6");
        assert!(
            current >= end && current <= y,
            "row jumped from {y} to {current}, expected {end}..{start}"
        );
        y = current;
        rt.frame(1. / 60.);
    }
    assert_eq!(y, end);
}

#[test]
fn repeating_done_uses_the_current_conversation_even_mid_animation() {
    let mut rt = runtime((1440., 900.));
    let first = top(&rt, "row-0");
    type_text(&mut rt, "eee");
    assert_eq!(rt.state.current().unwrap().id, "3");
    assert!(top(&rt, "conversation-3") > first);
    rt.frame(0.35);
    assert_eq!(top(&rt, "conversation-3"), first);
    assert_eq!(top(&rt, "mail-cursor"), first);
    type_text(&mut rt, "z");
    rt.frame(0.35);
    assert_eq!(rt.state.current().unwrap().id, "2");
    assert_eq!(top(&rt, "conversation-2"), first);
    assert_eq!(top(&rt, "mail-cursor"), first);
}
