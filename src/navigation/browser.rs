use super::*;
use wasm_bindgen::{JsCast, JsValue, closure::Closure};

const LOGIN_LINK: &str = "iridium-login-link";

impl State {
    pub fn attach_history(&mut self, wake: rune::Waker, returning: bool) {
        let Some(window) = web_sys::window() else {
            return;
        };
        let Ok(mut path) = window.location().pathname() else {
            return;
        };
        if let Ok(Some(storage)) = window.session_storage() {
            if returning
                && !self.device.proof.is_empty()
                && let Ok(Some(target)) = storage.get_item(LOGIN_LINK)
                && MailRoute::parse(&target).is_some()
            {
                path = target;
            }
            let _ = storage.remove_item(LOGIN_LINK);
        }
        let (send, changes) = mpsc::channel();
        let location = window.location();
        let on_pop = Closure::<dyn FnMut()>::new(move || {
            if let Ok(path) = location.pathname() {
                let _ = send.send(path);
                wake();
            }
        });
        if window
            .add_event_listener_with_callback("popstate", on_pop.as_ref().unchecked_ref())
            .is_err()
        {
            return;
        }
        // One listener for the lifetime of the web app, across all account switches.
        on_pop.forget();
        self.navigation.changes = Some(changes);
        self.navigation.publish = Some(publish);
        self.navigation.visit(path);
        if returning {
            self.navigation.path.clear();
        }
        if !self.sample()
            && let Some(id) = self.linked_account()
        {
            self.device.account = id;
        }
    }

    pub fn remember_link_for_login(&self) {
        if let Some(route) = &self.navigation.target
            && let Some(window) = web_sys::window()
            && let Ok(Some(storage)) = window.session_storage()
        {
            let _ = storage.set_item(LOGIN_LINK, &route.path());
        }
    }
}

fn publish(path: &str, replace: bool) -> bool {
    let Some(history) = web_sys::window().and_then(|w| w.history().ok()) else {
        return false;
    };
    if replace {
        history.replace_state_with_url(&JsValue::NULL, "", Some(path))
    } else {
        history.push_state_with_url(&JsValue::NULL, "", Some(path))
    }
    .is_ok()
}
