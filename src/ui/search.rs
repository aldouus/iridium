use super::*;

pub fn overlay(s: &State, l: Layout) -> El {
    let p = l.p;
    let pad = if l.phone {
        22.
    } else {
        (l.main * 0.052).clamp(38., 70.)
    };
    let name_width = if l.phone {
        0.
    } else {
        (l.main * 0.207).clamp(164., 280.)
    };
    let header = row()
        .w_full()
        .h(if l.phone { 60. } else { 74. })
        .center_y()
        .child(el().w(6.))
        .child(el().w(3.).h(28.).radius(1.).fill(p.unread))
        .child(el().w(pad - 9.))
        .child(
            text_input(&s.input, ui_font(16., REGULAR))
                .key("search-field")
                .label("Search")
                .single_line()
                .autofocus()
                .placeholder("Search", p.soft)
                .color(p.ink)
                .w(0.)
                .grow(1.)
                .h(20.)
                .on_edit(|s: &mut State| &mut s.input)
                .on_input_change(|s: &mut State, tx: &mut Tx| {
                    s.menu = 0;
                    tx.scroll_to_y("search-suggestions", 0.);
                })
                .on_submit(|s: &mut State, _: &mut Tx| s.submit_search(s.menu)),
        )
        .child(
            button("search-close", "Close search", p)
                .size(40., 40.)
                .child(icon(&CLOSE, 16.).color(p.soft))
                .on_press(|s: &mut State| s.back()),
        )
        .child(el().w(if l.phone { 4. } else { 18. }));
    let mut rows = scroll("search-suggestions");
    let mut history = false;
    for (i, (name, email)) in s.suggestions().into_iter().enumerate() {
        let index = i + 1;
        if email.is_empty() && !history {
            history = true;
            if i > 0 {
                rows = rows.child(col().padding(6.).w_full().child(rule(p)));
            }
        }
        let mut option = button(&format!("suggestion-{index}"), name, p)
            .w_full()
            .px(pad)
            .h(if l.phone { 50. } else { 36. })
            .radius(0.);
        if s.menu == index {
            option = option.fill(p.selected);
        }
        if email.is_empty() {
            option = option
                .child(line(name, 12.5, REGULAR, p.ink))
                .child(spacer());
        } else if l.phone {
            option = option.child(
                col()
                    .w_full()
                    .gap(3.)
                    .child(line(name, 14., REGULAR, p.ink))
                    .child(line(email, 12., REGULAR, p.muted)),
            );
        } else {
            option = option
                .child(line(name, 12.5, REGULAR, p.ink).w(name_width))
                .child(line(email, 12.5, REGULAR, p.muted))
                .child(spacer());
        }
        rows = rows.child(option.on_press(move |s: &mut State| s.submit_search(index)));
    }
    col()
        .key("search-surface")
        .role("search")
        .label("Search mail")
        .absolute(0., 0.)
        .size(l.main, l.h)
        .fill(p.bg)
        .modal_tx(true, |s: &mut State, _| s.back())
        .child(header)
        .child(rows)
}
