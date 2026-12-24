//! Mail links identify a mailbox by its address, never by a session or a token.
use crate::{
    mail::{Folder, Thread},
    state::{Panel, Screen, State},
};
use iridium_types::MailRoute;
use std::sync::mpsc;
use uuid::Uuid;

#[cfg(target_arch = "wasm32")]
mod browser;
#[cfg(test)]
mod tests;

#[derive(Default)]
pub struct Navigation {
    changes: Option<mpsc::Receiver<String>>,
    publish: Option<fn(&str, bool) -> bool>,
    path: String,
    replace: bool,
    target: Option<MailRoute>,
    waiting_for_account: bool,
    pub fetch: Option<Uuid>,
}

impl Navigation {
    pub fn reset(&mut self) {
        self.target = None;
        self.fetch = None;
        self.waiting_for_account = false;
        self.replace = true;
    }

    fn visit(&mut self, path: String) {
        self.reset();
        self.target = MailRoute::parse(&path);
        self.path = path;
    }
}

impl State {
    fn mail_route(&self, thread: Option<&str>) -> MailRoute {
        MailRoute {
            email: self.email().to_owned(),
            query: (self.folder == Folder::Search && !self.query.is_empty())
                .then(|| self.query.clone()),
            thread: thread.map(str::to_owned),
        }
    }

    pub fn private_link(&self, id: &str) -> String {
        let origin = crate::cache::web_origin(&self.device.endpoint);
        format!("{origin}{}", self.mail_route(Some(id)).path())
    }

    fn linked_account(&self) -> Option<String> {
        let email = &self.navigation.target.as_ref()?.email;
        self.device
            .identity
            .accounts
            .iter()
            .find(|a| a.email.eq_ignore_ascii_case(email))
            .map(|a| a.id.clone())
    }

    pub fn reconcile_reader(&mut self) {
        if self.screen != Screen::Reader {
            return;
        }
        if self.navigation.fetch.is_some() {
            // Sync can win the race with an individual thread request.
            if self.current().is_some() {
                self.open_linked_thread(self.active.clone());
            }
            return;
        }
        self.restore_reader_cursor();
    }

    fn restore_reader_cursor(&mut self) {
        if let Some(index) = self
            .rows()
            .iter()
            .position(|&i| self.mail.threads[i].id == self.active)
        {
            self.cursor = index;
        }
    }

    fn open_linked_thread(&mut self, id: String) {
        if self.folder == Folder::Search {
            // Gmail can match terms in parts of the message that the local index omits.
            self.results.insert(id.clone());
        }
        self.open_id(id);
        self.restore_reader_cursor();
    }

    fn finish_link(&mut self, request: Uuid, result: crate::network::Result<Thread>) {
        if self.navigation.fetch != Some(request) || self.screen != Screen::Reader {
            return;
        }
        self.navigation.fetch = None;
        match result {
            Ok(thread) if thread.id == self.active => {
                let id = thread.id.clone();
                // A concurrent sync may already have supplied the thread and local edits.
                if self.current().is_none() {
                    self.mail.merge(vec![thread], &[]);
                    self.dirty();
                }
                self.open_linked_thread(id);
            }
            _ if self.current().is_some() => self.open_linked_thread(self.active.clone()),
            Err(e) if e.code != 404 && e.code != 400 => self.error(e),
            _ => self.toast("This conversation is unavailable."),
        }
    }

    fn follow_link(&mut self, route: MailRoute) {
        self.close_preview();
        let same_list = if let Some(q) = &route.query {
            self.folder == Folder::Search && self.query == *q
        } else {
            self.folder != Folder::Search && self.folder != Folder::Drafts
        };
        self.panel = Panel::None;
        self.settings_cursor = None;
        if same_list && self.screen != Screen::Compose {
            // Both directions should keep the loaded result pages and highlighted row.
            if self.screen == Screen::Reader {
                self.back();
            }
        } else if let Some(query) = route.query {
            self.search(query);
        } else {
            self.choose(Folder::Important);
        }
        let Some(id) = route.thread else { return };
        if self.mail.threads.iter().any(|t| t.id == id) {
            self.open_linked_thread(id);
            return;
        }
        self.screen = Screen::Reader;
        self.remote_images.clear();
        self.active.clone_from(&id);
        self.sidebar_thread = None;
        self.agenda = Default::default();
        self.expanded.clear();
        self.revealed_history.clear();
        if self.sample() {
            return;
        }
        let request = Uuid::new_v4();
        self.navigation.fetch = Some(request);
        let api = self.api();
        self.background(
            async move { api.linked_thread(&id).await },
            move |s, result, _| s.finish_link(request, result),
        );
    }

    fn restore_link(&mut self) -> bool {
        let Some(route) = &self.navigation.target else {
            return false;
        };
        if !self.device.proof.is_empty()
            || self.net.loading
            || self.editor.pending_files > 0
            || (!self.device.account.is_empty() && self.email().is_empty())
        {
            return false;
        }
        if !route.email.eq_ignore_ascii_case(self.email()) {
            if let Some(account) = self.linked_account().filter(|_| !self.sample()) {
                self.switch(account);
                return true;
            }
            if !self.navigation.waiting_for_account {
                self.navigation.waiting_for_account = true;
                let address = route.email.clone();
                self.show(Panel::Accounts);
                self.toast(format!("Connect {address} to open this link."));
                return true;
            }
            if self.panel == Panel::None {
                self.navigation.reset();
            }
            return false;
        }
        let route = self.navigation.target.take().unwrap();
        self.navigation.waiting_for_account = false;
        self.follow_link(route);
        true
    }

    // A history traversal changes the reader without adding another history entry.
    // Ignore temporary UI such as the search field and the draft editor.
    fn history_update(&mut self) -> Option<(String, bool)> {
        if self.net.loading
            || self.navigation.target.is_some()
            || self.screen == Screen::Compose
            || self.email().is_empty()
            || !self.device.proof.is_empty()
        {
            return None;
        }
        let thread = (self.screen == Screen::Reader).then_some(self.active.as_str());
        let path = if self.sample() && thread.is_none() && self.folder != Folder::Search {
            "/".to_owned()
        } else {
            self.mail_route(thread).path()
        };
        let replace = std::mem::take(&mut self.navigation.replace);
        if path == self.navigation.path {
            return None;
        }
        self.navigation.path.clone_from(&path);
        Some((path, replace))
    }

    pub fn poll_navigation(&mut self) -> bool {
        let Some(changes) = &self.navigation.changes else {
            return false;
        };
        if let Some(path) = changes.try_iter().last() {
            self.navigation.visit(path);
            if self.navigation.target.is_none() {
                self.navigation.target = Some(MailRoute {
                    email: self.email().to_owned(),
                    query: None,
                    thread: None,
                });
            }
        }
        let changed = self.restore_link();
        if let Some((path, replace)) = self.history_update()
            && let Some(publish) = self.navigation.publish
            && !publish(&path, replace)
        {
            self.toast("The browser could not update the address.");
            return true;
        }
        changed
    }
}
