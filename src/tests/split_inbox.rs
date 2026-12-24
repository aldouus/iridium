use super::*;
use crate::splits::{CALENDAR_QUERY, InboxTab};
#[cfg(target_arch = "wasm32")]
use wasm_bindgen_test::wasm_bindgen_test as test;

const GITHUB: &str = "from:github.com";

fn names(s: &State) -> Vec<String> {
    s.inbox_tabs()
        .map(|(tab, _)| tab.name(s).to_owned())
        .collect()
}

#[test]
fn tab_cycles_visible_inboxes_in_display_order() {
    let mut rt = runtime((1440., 900.));
    rt.state.set_split(GITHUB, true);
    rt.state.set_split("from:inactive", true);
    rt.state.set_split("from:inactive", false);
    rt.state.move_split(
        &InboxTab::Query(GITHUB.into()),
        &InboxTab::Query(CALENDAR_QUERY.into()),
        false,
    );
    rt.invalidate();
    rt.frame(0.);
    assert_eq!(
        names(&rt.state),
        ["Important", "GitHub", "Calendar", "Other"]
    );
    click(&mut rt, "split-0");
    for (back, expected) in [
        (false, ["Calendar", "Other", "Important", "GitHub"]),
        (true, ["Important", "Other", "Calendar", "GitHub"]),
    ] {
        for name in expected {
            chord(&mut rt, Key::Tab, false, back);
            let (tab, _) = rt
                .state
                .inbox_tabs()
                .find(|(tab, _)| tab.selected(&rt.state))
                .unwrap();
            assert_eq!(tab.name(&rt.state), name);
        }
    }
    type_text(&mut rt, "g");
    press(&mut rt, Key::Tab);
    assert_eq!(rt.state.query, CALENDAR_QUERY);
}

#[test]
fn tab_cycles_only_when_the_inbox_tabs_are_available() {
    let mut rt = runtime((1440., 900.));
    rt.state.settings_cursor = Some(0);
    press(&mut rt, Key::Tab);
    assert_eq!(rt.state.settings_cursor, Some(0));
    rt.state.search("unrelated search".into());
    chord(&mut rt, Key::Tab, false, true);
    assert_eq!(rt.state.folder, Folder::Search);
    assert_eq!(rt.state.query, "unrelated search");
    rt.state.choose(Folder::Important);
    for mods in [
        Mods {
            alt: true,
            ..Mods::NONE
        },
        Mods {
            ctrl: true,
            ..Mods::NONE
        },
        Mods {
            cmd: true,
            ..Mods::NONE
        },
    ] {
        rt.key(KeyEvent {
            key: Key::Tab,
            mods,
        });
        assert_eq!(rt.state.folder, Folder::Important);
    }
    rt.state.select(0, false);
    press(&mut rt, Key::Tab);
    assert!(!rt.state.selected.is_empty());
    rt.state.clear_selection();
    assert_eq!(rt.state.folder, Folder::Important);
    rt.state.show(Panel::SplitSettings);
    press(&mut rt, Key::Tab);
    assert_eq!(rt.state.panel, Panel::SplitSettings);
    assert_eq!(rt.state.folder, Folder::Important);
}

#[test]
fn tab_cycles_skip_hidden_inboxes_and_leave_a_single_tab_unchanged() {
    let mut rt = runtime((1440., 900.));
    rt.state.set_split("from:absent.example", true);
    rt.state.mail.hide_empty = true;
    assert_eq!(names(&rt.state), ["Important", "Other"]);
    press(&mut rt, Key::Tab);
    assert_eq!(rt.state.folder, Folder::Other);
    chord(&mut rt, Key::Tab, false, true);
    assert_eq!(rt.state.folder, Folder::Important);
    rt.state.mail.threads.clear();
    rt.state.filter = Filter::Starred;
    assert_eq!(names(&rt.state), ["Important"]);
    press(&mut rt, Key::Tab);
    assert_eq!(rt.state.filter, Filter::Starred);
}

#[test]
fn split_hover_changes_only_the_target_text_in_both_themes() {
    for theme in [rune::ColorScheme::Dark, rune::ColorScheme::Light] {
        let mut rt = runtime((1440., 900.));
        rt.state.device.theme = theme;
        rt.invalidate();
        rt.frame(0.);
        let color = |rt: &Runtime<State>, title: &str| {
            rt.elements()
                .into_iter()
                .find(|e| e.path.contains("/inbox-tabs/") && e.text.as_deref() == Some(title))
                .unwrap()
                .text_color
                .unwrap()
                .luminance()
        };
        let before = color(&rt, "Calendar");
        let active = color(&rt, "Important");
        let (x, y) = rt.find("calendar-tab").unwrap();
        rt.pointer_move(x, y);
        rt.frame(1. / 60.);
        let hovered = color(&rt, "Calendar");
        assert!((hovered - active).abs() < (before - active).abs());
        assert_ne!(hovered, active);
        assert_eq!(color(&rt, "Other"), before);
        assert!(
            rt.elements()
                .iter()
                .filter(|e| e.path.contains("/inbox-tabs/"))
                .all(|e| e.effective_fill.is_none())
        );
        rt.pointer_move(x, 200.);
        rt.frame(1. / 60.);
        assert_eq!(color(&rt, "Calendar"), before);
    }
}

fn drag(rt: &mut Runtime<State>, from: &str, to: &str) {
    let (x, y) = rt.find(from).unwrap();
    let (tx, ty) = rt.find(to).unwrap();
    rt.pointer_move(x, y);
    rt.frame(0.);
    rt.pointer_down(x, y);
    rt.pointer_move(tx, ty);
    rt.frame(1. / 60.);
    assert!(rt.is_app_dragging(), "{from} did not start a drag");
    assert!(rt.find("split-insertion").is_some(), "no marker on {to}");
    rt.pointer_up(tx, ty);
    rt.frame(1. / 60.);
    assert!(!rt.is_app_dragging());
    assert!(rt.state.split_drop.is_none());
}

#[test]
fn split_drags_change_both_views_and_keyboard_order_without_opening_a_tab() {
    let mut rt = runtime((1440., 900.));
    rt.state.set_split(GITHUB, true);
    rt.invalidate();
    rt.frame(0.);
    assert_eq!(
        names(&rt.state),
        ["Important", "Calendar", "GitHub", "Other"]
    );
    assert!(rt.find("split-0").unwrap().0 < rt.find("tab-Other").unwrap().0);
    drag(&mut rt, "split-0", "calendar-tab");
    assert_eq!(rt.state.folder, Folder::Important);
    assert_eq!(
        names(&rt.state),
        ["Important", "GitHub", "Calendar", "Other"]
    );
    assert!(rt.find("split-0").unwrap().0 < rt.find("calendar-tab").unwrap().0);
    press(&mut rt, Key::Tab);
    assert_eq!(rt.state.query, GITHUB);
    assert!(rt.find("tab-Other").is_some());
    click(&mut rt, "split-settings");
    assert!(rt.find("split-edit-0").unwrap().1 < rt.find("split-calendar").unwrap().1);
    drag(
        &mut rt,
        "split-edit-0/split-tools/split-grip",
        "split-calendar",
    );
    assert_eq!(rt.state.panel, Panel::SplitSettings);
    assert_eq!(rt.state.query, GITHUB);
    assert!(rt.find("split-edit-0").unwrap().1 > rt.find("split-calendar").unwrap().1);
    press(&mut rt, Key::Escape);
    assert!(rt.find("split-0").unwrap().0 > rt.find("calendar-tab").unwrap().0);
    chord(&mut rt, Key::Tab, false, true);
    assert_eq!(rt.state.query, CALENDAR_QUERY);
    drag(&mut rt, "tab-Other", "tab-Important");
    assert_eq!(
        names(&rt.state),
        ["Other", "Important", "Calendar", "GitHub"]
    );
    let (x, y) = rt.find("tab-Important").unwrap();
    let (tx, ty) = rt.find("split-0").unwrap();
    rt.pointer_down(x, y);
    rt.pointer_move(tx, ty);
    rt.frame(1. / 60.);
    assert!(rt.state.split_drop.is_some());
    press(&mut rt, Key::Escape);
    rt.pointer_up(tx, ty);
    rt.frame(0.);
    assert!(rt.state.split_drop.is_none());
    assert_eq!(
        names(&rt.state),
        ["Other", "Important", "Calendar", "GitHub"]
    );
    assert_eq!(rt.state.query, CALENDAR_QUERY);
}

#[test]
fn split_order_survives_reload_hidden_tabs_and_query_edits() {
    use InboxTab::*;
    let mut s = State::demo();
    s.set_split(GITHUB, true);
    s.set_split("from:alex", true);
    let github = Query(GITHUB.into());
    let calendar = Query(CALENDAR_QUERY.into());
    s.move_split(&github, &calendar, false);
    let threads = std::mem::take(&mut s.mail.threads);
    s.mail = serde_json::from_slice(&serde_json::to_vec(&s.mail).unwrap()).unwrap();
    s.mail.threads = threads;
    assert_eq!(
        names(&s),
        ["Important", "GitHub", "Calendar", "from:alex", "Other"]
    );
    s.set_split(GITHUB, false);
    s.mail.hide_empty = true;
    assert_eq!(names(&s), ["Important", "from:alex", "Other"]);
    s.set_split(GITHUB, true);
    s.mail.hide_empty = false;
    s.search("from:alex".into());
    s.edit_split("from:alex");
    s.split_form.name = rune::TextEdit::new("Team");
    s.split_form.definition = rune::TextEdit::new("from:team");
    s.save_split();
    assert_eq!(s.query, "from:team");
    s.set_split("from:new", true);
    assert_eq!(
        names(&s),
        [
            "Important",
            "GitHub",
            "Calendar",
            "Team",
            "from:new",
            "Other"
        ]
    );
    s.move_split(&Other, &calendar, false);
    s.set_split("from:last", true);
    assert_eq!(
        names(&s),
        [
            "Important",
            "GitHub",
            "from:last",
            "Other",
            "Calendar",
            "Team",
            "from:new"
        ]
    );
}

#[test]
fn split_tabs_reveal_the_selection_on_a_narrow_web_layout() {
    let mut rt = runtime((390., 844.));
    rt.state.set_split(GITHUB, true);
    rt.state.set_split("is:starred", true);
    rt.invalidate();
    rt.frame(0.);
    chord(&mut rt, Key::Tab, false, true);
    assert_eq!(rt.state.folder, Folder::Other);
    rt.frame(1. / 60.);
    let rect = |key| {
        rt.elements()
            .into_iter()
            .find(|e| e.key.as_deref() == Some(key))
            .unwrap()
            .rect
    };
    let [x, _, w, _] = rect("tab-Other");
    let [left, _, width, _] = rect("inbox-tabs");
    assert!(
        x >= left && x + w <= left + width + 0.1,
        "{x} + {w} outside {left} + {width}"
    );
}
