use super::*;
use crate::folders::Target;
use rune::{Anim, Curve, Easing, Edge, Transition};

pub(super) fn trigger(l: Layout) -> El {
    glyph(
        "folders",
        "Mailboxes",
        &MENU,
        l.p,
        Command::Show(Panel::Folders),
    )
    .size(if l.phone { 40. } else { 30. }, 40.)
}

fn avatar(s: &State, p: Palette) -> El {
    let circle = el()
        .size(32., 32.)
        .radius(16.)
        .fill(p.selected)
        .border(2., p.soft)
        .center();
    if let Some(file) = s
        .account_photo
        .as_ref()
        .and_then(|photo| photo.file.as_ref())
        && let Some(images) = &s.images
        && let Some(image) = s.attachment_images.avatar(file, images)
    {
        return circle.child(
            el().key("account-photo")
                .size(28., 28.)
                .clip_rounded(14.)
                .child(
                    el().w_full()
                        .h_full()
                        .pixels_fit(image.pixels(), rune::SurfaceFit::Fill),
                ),
        );
    }
    let initial = s
        .email()
        .chars()
        .next()
        .unwrap_or('?')
        .to_uppercase()
        .to_string();
    circle.child(label(initial, 14., MEDIUM, p.ink).key("account-initial"))
}

pub(super) fn view(s: &State, l: Layout) -> El {
    let p = l.p;
    let width = l.main.min(416.).min(if l.phone { l.w - 32. } else { l.w });
    let inset = if l.phone { 24. } else { 63. };
    let end = if l.phone { 16. } else { 36. };
    let accent = if p.dark { gray(198) } else { gray(87) };
    let header = button("mail-accounts", "Switch accounts", p)
        .w_full()
        .h(if l.phone { 68. } else { 78. })
        .child(el().w(inset))
        .child(avatar(s, p))
        .child(el().w(14.))
        .child(line(s.email(), 12.5, MEDIUM, p.ink))
        .child(spacer())
        .child(icon(&RIGHT, 15.).color(p.soft))
        .child(el().w(end))
        .on_press(|s: &mut State| s.show(Panel::Accounts));
    let count = s
        .mail
        .threads
        .iter()
        .filter(|t| t.has("UNREAD") && t.has("INBOX") && !t.has("TRASH") && !t.has("SPAM"))
        .count();
    let mut list = scroll("mailbox-list").px(6.);
    for (i, entry) in s.folders.iter().enumerate() {
        if entry.divider {
            list = list.child(
                row()
                    .h(24.)
                    .w_full()
                    .center_y()
                    .child(el().w(inset - 6.))
                    .child(el().h(1.).grow(1.).fill(p.rule))
                    .child(el().w(end - 6.)),
            );
        }
        let focus = s.menu == i;
        let active = entry.active(s);
        let mut item = button(&format!("folder-{i}"), &entry.name, p)
            .w_full()
            .h(if l.phone { 42. } else { 36. })
            .radius(2.)
            .child(
                el().w(3.)
                    .h_full()
                    .corners([1., 0., 0., 1.])
                    .fill(if active { accent } else { p.bg.alpha(0.) }),
            )
            .child(el().w(inset - 9. + entry.depth.min(4) as f32 * 26.))
            .child(line(
                &entry.name,
                if l.phone { 14. } else { 12.5 },
                if active { MEDIUM } else { REGULAR },
                p.ink,
            ));
        if focus {
            let selected = if p.dark { gray(68) } else { p.selected };
            item = item.fill(selected).hover_fill(selected);
        }
        if matches!(entry.target, Target::Mail(Folder::Important)) {
            for (f, key) in [
                (Folder::Important, "drawer-important"),
                (Folder::Other, "drawer-other"),
            ] {
                if f == Folder::Other {
                    item = item.child(label("·", 12., REGULAR, p.soft));
                }
                let color = if s.folder == f { p.ink } else { p.muted };
                item = item.child(
                    button(key, f.name(), p)
                        .px(6.)
                        .h(30.)
                        .child(line(f.name(), 12.5, REGULAR, color))
                        .on_press(move |s: &mut State| s.choose(f)),
                );
            }
            item = item.child(spacer());
            if count > 0 {
                item = item.child(label(count.to_string(), 12., REGULAR, p.muted));
            }
        } else {
            if matches!(entry.target, Target::Show(Panel::Rules)) {
                item = item
                    .child(el().w(5.))
                    .child(icon(&SPARKLE, 13.).color(p.soft));
            }
            item = item.child(spacer());
        }
        list = list.child(
            item.child(el().w(end - 6.))
                .on_press(move |s: &mut State| s.open_folder_entry(i)),
        );
    }
    let drawer = col()
        .key("mailbox-drawer")
        .role("navigation")
        .label("Mailboxes")
        .animated_changes()
        .transition(Transition::move_edge(Edge::Leading))
        .transition_motion(Curve::tween(0.2, Easing::EASE_OUT), Anim::INSTANT)
        .size(width, l.h)
        .fill(p.side)
        .shadow(5., 18., gray(0).alpha(if p.dark { 0.35 } else { 0.12 }))
        .child(header.instant_entrances())
        .child(list.instant_entrances().child(el().h(18.)));
    // Keep the hit area still so a pointer moving to a folder cannot outrun the slide.
    el().key("mailbox-region")
        .absolute(0., 0.)
        .size(width, l.h)
        .modal(true, State::back)
        .hit()
        .on_hover_change(|s: &mut State, inside, _| {
            if !inside && s.panel == Panel::Folders {
                s.back();
            }
        })
        .child(drawer)
}
