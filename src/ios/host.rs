use super::{Intent, State, apply, page, snapshot};
use std::{
    cell::{Cell, RefCell},
    ffi::c_void,
};

type Publish = fn(&[u8]);

// iOS owns a single UIWindowScene. UIKit callbacks must never re-enter a
// running Rune frame. Consume actions on the next poll on the same main thread.
thread_local! {
    static PUBLISH: Cell<Option<Publish>> = const { Cell::new(None) };
    static PREVIOUS: RefCell<Vec<u8>> = const { RefCell::new(Vec::new()) };
    static REQUESTS: RefCell<Vec<Intent>> = const { RefCell::new(Vec::new()) };
}

pub fn dispatch(bytes: &[u8]) {
    if let Ok(intent) = serde_json::from_slice(bytes) {
        REQUESTS.with_borrow_mut(|queue| queue.push(intent));
    }
}

pub fn mount(publish: Publish) -> *mut c_void {
    PUBLISH.set(Some(publish));
    PREVIOUS.take();
    REQUESTS.take();
    let mut spec = crate::spec();
    spec.poll = Some(|state, clock, tx| {
        let requests = REQUESTS.take();
        let mut changed = !requests.is_empty();
        for intent in requests {
            // An interactive dismissal already removed the UIKit page. Send
            // the current route even if the core had to reject the dismissal.
            if intent.action == "dismiss" {
                PREVIOUS.take();
            }
            apply(state, intent, tx);
        }
        changed |= state.poll(clock, tx);
        // Search from keyboard shortcuts and the command menu uses the native tab too.
        if state.screen == super::Screen::List && state.panel == super::Panel::Search {
            state.panel = super::Panel::None;
            super::tab(state, "search");
            changed = true;
        }
        changed
    });
    spec.view = |s: &State, cx| {
        if let Some(publish) = PUBLISH.get()
            && let Ok(bytes) = serde_json::to_vec(&snapshot(s))
            && PREVIOUS.with_borrow(|previous| *previous != bytes)
        {
            publish(&bytes);
            PREVIOUS.set(bytes);
        }
        match page(s) {
            "compose" if super::composer::native(s) => rune::el().w_full().h_full(),
            "reader" | "compose" | "panel" => crate::ui::view(s, cx),
            _ => rune::el().w_full().h_full(),
        }
    };
    rune::ios::view_app(crate::app(spec))
}
