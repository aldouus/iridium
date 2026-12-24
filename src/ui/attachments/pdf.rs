use super::*;
use crate::pdf::PdfError;
use reader_rune_view::{Fit, PdfView, PdfViewEvent, PdfViewTheme, reader_core::LinkTarget};
use rune::{
    ArenaDecision, ArenaEvent, ArenaMember, ArenaResolution, ContactTracker, PanRecognizer,
    PinchRotateRecognizer, RecognizerOutput,
};

// Let Darkline handle taps, mouse selection and long presses.
// Claim only a one-finger swipe that moves beyond Rune's touch threshold.
struct PdfSwipe {
    pan: PanRecognizer,
    moving: bool,
}

impl ArenaMember for PdfSwipe {
    fn on_event(
        &mut self,
        event: &ArenaEvent,
        contacts: &ContactTracker,
        out: &mut Vec<RecognizerOutput>,
    ) -> ArenaDecision {
        if let ArenaEvent::Pointer(e) = event {
            let held = !self.moving
                && contacts
                    .get(e.contact_id)
                    .is_some_and(|c| e.time - c.down_time >= rune::DEFAULT_LONG_PRESS_DELAY);
            if !e.touch || held {
                // Rejecting would award the gesture to the only remaining
                // recognizer (pinch) and cancel Darkline's text selection.
                return ArenaDecision::Pending;
            }
        }
        let decision = self.pan.on_event(event, contacts, out);
        self.moving |= decision == ArenaDecision::Accept;
        decision
    }

    fn on_resolve(&mut self, resolution: ArenaResolution, out: &mut Vec<RecognizerOutput>) {
        self.pan.on_resolve(resolution, out);
    }

    fn reset(&mut self) {
        self.pan.reset();
        self.moving = false;
    }
}

pub(super) fn content(s: &State, p: Palette) -> El {
    if s.pdf.active().is_none() {
        let status = match s.pdf.error {
            Some(PdfError::Invalid) => {
                label("Iridium could not preview this PDF.", 14., REGULAR, p.muted)
                    .key("preview-error")
                    .wrap_anywhere()
            }
            Some(error) => password_prompt(s, p, error),
            None => label("Loading PDF…", 14., REGULAR, p.muted).key("preview-loading"),
        };
        return el().w_full().grow(1.).center().px(20.).child(status);
    }
    let theme = PdfViewTheme {
        canvas_bg: gray(32),
        scrollbar: p.muted.alpha(0.5),
        scrollbar_hot: p.muted,
        ui_font: Some(ui_font(13., REGULAR)),
        ..PdfViewTheme::dark()
    };
    reader_rune_view::view(s, |s| s.pdf.viewer(), |s| s.pdf.viewer_mut())
        .key("preview-pdf")
        .theme(&theme)
        .on_event(|s, event, tx| {
            if let PdfViewEvent::LinkClicked {
                target: LinkTarget::Uri(url),
                ..
            } = event
                && crate::mime::web_url(&url)
                && tx.open_url(&url).is_err()
            {
                s.toast("Iridium could not open the link.");
            }
        })
        .build()
        .on_touch(|s: &mut State, _, _| {
            // Stop on contact, then let Rune decide between a tap and a swipe.
            s.pdf.stop_scroll();
            false
        })
        .on_gesture_arena(
            |arena| {
                arena.add(PdfSwipe {
                    pan: PanRecognizer::new().with_max_contacts(Some(1)),
                    moving: false,
                });
                // Rune also sends wheel events during a pinch. Darkline resets
                // the pending zoom on each wheel event, so handle them together.
                arena.add(PinchRotateRecognizer::new().with_rotate(false));
            },
            |s: &mut State, event, tx| s.pdf.gesture(event.output, tx),
        )
}

fn password_prompt(s: &State, p: Palette, error: PdfError) -> El {
    let prompt = if error == PdfError::IncorrectPassword {
        "The password was incorrect. Try again."
    } else {
        "Enter the password for this PDF."
    };
    col()
        .w_full()
        .max_w(320.)
        .gap(14.)
        .child(label(prompt, 14., REGULAR, p.ink).wrap_anywhere())
        .child(
            row()
                .w_full()
                .center_y()
                .gap(10.)
                .child(
                    rune::secret_input(&s.pdf.password, ui_font(14., REGULAR))
                        .key("pdf-password")
                        .label("PDF password")
                        .single_line()
                        .w(0.)
                        .grow(1.)
                        .min_w(0.)
                        .h(40.)
                        .px(12.)
                        .py(10.)
                        .border(1., p.soft)
                        .radius(6.)
                        .color(p.ink)
                        .placeholder("Password", p.muted)
                        .on_secret_edit(|s: &mut State| &mut s.pdf.password)
                        .on_submit(|s: &mut State, _| s.unlock_pdf()),
                )
                .child(
                    button("pdf-unlock", "Open PDF", p)
                        .h(40.)
                        .px(16.)
                        .fill(p.ink)
                        .hover_fill(gray(228))
                        .press_fill(gray(198))
                        .child(label("Open", 14., REGULAR, p.bg))
                        .on_press(|s: &mut State| s.unlock_pdf()),
                ),
        )
}

pub(super) fn controls(pdf: &PdfView, l: Layout, p: Palette) -> El {
    let size = if l.touch {
        ((l.w - 124.) / 5.).clamp(30., 44.)
    } else {
        34.
    };
    let action =
        |key: &str, name: &str, glyph: &'static Icon, enabled: bool, run: fn(&mut PdfView)| {
            if !enabled {
                return el()
                    .size(size, size)
                    .center()
                    .child(icon(glyph, 17.).color(p.rule));
            }
            button(key, name, p)
                .help(name)
                .size(size, size)
                .preserve_focus_on_press(true)
                .child(icon(glyph, 17.).color(p.ink))
                .on_press(move |s: &mut State| {
                    s.pdf.stop_scroll();
                    run(s.pdf.viewer_mut());
                })
        };
    let page = pdf.current_page() + 1;
    let count = pdf.page_count();
    let width = pdf.fit() == Fit::Width;
    let divider = || {
        el().w(1.)
            .h(18.)
            .mx(if l.phone { 2. } else { 8. })
            .fill(p.rule)
    };
    row()
        .center_y()
        .child(action("pdf-prev", "Previous page", &UP, page > 1, |view| {
            view.go_to_page(view.current_page().saturating_sub(1));
        }))
        .child(
            row()
                .center()
                .min_w(46.)
                .child(label(format!("{page} / {count}"), 13., REGULAR, p.ink).key("pdf-pages")),
        )
        .child(action(
            "pdf-next",
            "Next page",
            &DOWN,
            page < count,
            |view| {
                view.go_to_page(view.current_page() + 1);
            },
        ))
        .child(divider())
        .child(action(
            "pdf-zoom-out",
            "Zoom out",
            &MINUS,
            true,
            PdfView::zoom_out,
        ))
        .child(row().center().w(48.).child(
            label(format!("{:.0}%", pdf.zoom() * 100.), 13., REGULAR, p.ink).key("pdf-zoom"),
        ))
        .child(action(
            "pdf-zoom-in",
            "Zoom in",
            &PLUS,
            true,
            PdfView::zoom_in,
        ))
        .child(divider())
        .child(action(
            "pdf-fit",
            if width { "Fit page" } else { "Fit width" },
            if width { &FIT_PAGE } else { &FIT_WIDTH },
            true,
            |view| {
                view.set_fit(if view.fit() == Fit::Width {
                    Fit::Page
                } else {
                    Fit::Width
                })
            },
        ))
}
