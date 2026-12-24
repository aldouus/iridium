use crate::{
    cache::{self, Device},
    mail::*,
    network::{Api, Failure},
    state::{Panel, Screen, State},
};
#[cfg(not(target_vendor = "apple"))]
use ewebsock::WsSender;
use ewebsock::{WsEvent, WsMessage, WsReceiver};
#[cfg(target_vendor = "apple")]
type WsSender = futures::channel::oneshot::Sender<()>;
use iridium_types::{Identity, Signal};
use rune::{Tx, Waker};
use std::{sync::mpsc, time::Duration};

type Update = Box<dyn FnOnce(&mut State, &mut Tx) + Send>;
struct Completion {
    epoch: u64,
    update: Update,
}

enum Transition {
    Switch(String),
    SignIn,
    End(bool),
}
#[derive(PartialEq)]
enum LoginIssue {
    Expired,
    Revoked,
}

pub struct Connection {
    send: mpsc::Sender<Completion>,
    recv: mpsc::Receiver<Completion>,
    wake: Waker,
    epoch: u64,
    socket: Option<(WsSender, WsReceiver)>,
    reconnect: i64,
    pub busy: bool,
    pub loading: bool,
    pub authenticating: bool,
    pub error: String,
    sync_at: i64,
    retry: i64,
    refresh: bool,
    listing: Option<(Option<String>, String)>,
    saving: bool,
    storage_retry: i64,
    pending: Option<Transition>,
    login_issue: Option<LoginIssue>,
    pub(crate) ending: bool,
    dirty: bool,
    flush: bool,
    revision: u64,
}
impl Default for Connection {
    fn default() -> Self {
        let (send, recv) = mpsc::channel();
        Self {
            send,
            recv,
            wake: std::sync::Arc::new(|| {}),
            epoch: 0,
            socket: None,
            reconnect: 0,
            busy: false,
            loading: false,
            authenticating: false,
            error: String::new(),
            sync_at: 0,
            retry: 0,
            refresh: false,
            listing: None,
            saving: false,
            storage_retry: 0,
            pending: None,
            login_issue: None,
            ending: false,
            dirty: false,
            flush: false,
            revision: 0,
        }
    }
}

#[cfg(not(target_arch = "wasm32"))]
pub(crate) fn spawn(task: impl Future<Output = ()> + Send + 'static) {
    static RUNTIME: std::sync::OnceLock<tokio::runtime::Runtime> = std::sync::OnceLock::new();
    RUNTIME
        .get_or_init(|| {
            tokio::runtime::Builder::new_multi_thread()
                .worker_threads(3)
                .enable_all()
                .build()
                .unwrap()
        })
        .spawn(task);
}
#[cfg(target_arch = "wasm32")]
fn spawn(task: impl Future<Output = ()> + 'static) {
    wasm_bindgen_futures::spawn_local(task)
}

#[cfg(not(target_arch = "wasm32"))]
pub trait Portable: Send {}
#[cfg(not(target_arch = "wasm32"))]
impl<T: Send> Portable for T {}
#[cfg(target_arch = "wasm32")]
pub trait Portable {}
#[cfg(target_arch = "wasm32")]
impl<T> Portable for T {}

impl State {
    pub fn background<T: Send + 'static>(
        &self,
        task: impl Future<Output = T> + Portable + 'static,
        apply: impl FnOnce(&mut Self, T, &mut Tx) + Send + 'static,
    ) {
        let epoch = self.net.epoch;
        let send = self.net.send.clone();
        let wake = self.net.wake.clone();
        spawn(async move {
            let result = task.await;
            let _ = send.send(Completion {
                epoch,
                update: Box::new(move |s, tx| apply(s, result, tx)),
            });
            wake();
        })
    }
    pub(crate) fn api(&self) -> Api {
        Api::new(
            self.device.endpoint.clone(),
            self.device.session.clone(),
            self.device.account.clone(),
        )
    }
    pub(crate) fn waker(&self) -> Waker {
        self.net.wake.clone()
    }
    pub fn save_device(&mut self) {
        if self.device.save().is_err() {
            self.toast("Iridium could not save the device settings.")
        }
    }
    pub fn dirty(&mut self) {
        if self.sample() || self.net.loading || self.net.ending {
            return;
        }
        self.net.dirty = true;
        (self.net.wake)();
    }
    fn persist(&mut self) {
        if self.net.saving || !self.net.dirty || self.device.account.is_empty() || self.net.loading
        {
            return;
        }
        self.net.dirty = false;
        self.net.saving = true;
        let key = self.device.account.clone();
        if self.screen == Screen::Compose {
            self.save_edit();
        }
        let changes = cache::Commit::take(&mut self.mail);
        self.background(
            async move { cache::save(&key, Some(&changes)).await.map_err(|_| changes) },
            |s, result, _| {
                s.net.saving = false;
                if let Err(changes) = result {
                    changes.retry(&mut s.mail);
                    s.net.error = "The device could not save the mailbox. Check storage.".into();
                    s.net.dirty = true;
                    s.net.storage_retry = now() + 15;
                }
            },
        );
    }
    pub fn setup(&mut self, wake: Waker) {
        self.images = Some(std::sync::Arc::new(rune::ImageCache::new(wake.clone())));
        self.net.wake = wake;
        // The iOS host does not run Rune's desktop scene selector.
        #[cfg(all(target_os = "ios", target_abi = "sim", debug_assertions))]
        if let Some(name) = std::env::args().skip_while(|s| s != "--scene").nth(1)
            && let Some((_, apply)) = crate::spec().scenes.iter().find(|(n, _)| *n == name)
        {
            crate::demo::load_favicons(self);
            apply(self);
            return;
        }
        #[cfg(not(target_arch = "wasm32"))]
        if std::env::args().any(|a| {
            matches!(
                a.as_str(),
                "--snap" | "--tree" | "--scene" | "--script" | "--demo" | "--list-scenes"
            )
        }) {
            crate::demo::load_favicons(self);
            return;
        }
        self.device = Device::load();
        self.side = !self.device.hide_side;
        let code = cache::code();
        #[cfg(target_arch = "wasm32")]
        self.attach_history(self.net.wake.clone(), code.is_some());
        self.resume_sign_in(code);
        if self.sample() {
            crate::demo::load_favicons(self);
        }
    }
    pub(crate) fn resume_sign_in(&mut self, code: Option<String>) {
        // Older native clients persisted a proof for manual sign-in. Discard it on upgrade.
        let cancelled =
            code.as_deref() == Some("") || (code.is_none() && !self.device.proof.is_empty());
        let code = code.filter(|value| !value.is_empty());
        if !self.sample() {
            let id = self.device.account.clone();
            self.switch(id);
            if code.is_none() {
                self.identify();
            }
        }
        if cancelled {
            self.device.proof.clear();
            self.save_device();
            self.toast("Google sign-in did not complete.");
        } else if let Some(code) = code {
            self.exchange(code)
        }
    }
    // A mailbox change must not orphan an in-flight write or resend an accepted message.
    fn defer(&mut self, transition: Transition) -> bool {
        if self.net.flush || self.net.saving || self.net.dirty {
            self.net.pending = Some(transition);
            (self.net.wake)();
            return true;
        }
        false
    }
    pub fn sign_in(&mut self) {
        if self.net.authenticating
            || self.net.ending
            || self.wait_for_files()
            || self.defer(Transition::SignIn)
        {
            return;
        }
        let mut api = self.api();
        if self.net.login_issue == Some(LoginIssue::Expired) {
            api.session.clear()
        }
        self.toast("Connecting to Google…");
        self.net.authenticating = true;
        #[cfg(target_arch = "wasm32")]
        self.background(async move { api.begin(None).await }, |s, result, _| {
            s.net.authenticating = false;
            match result {
                Ok((url, proof)) => s.redirect_to_google(proof, || {
                    web_sys::window().is_some_and(|w| w.location().set_href(&url).is_ok())
                }),
                Err(e) => s.error(e),
            }
        });
        #[cfg(not(target_arch = "wasm32"))]
        self.background(
            crate::oauth::Login::begin(api),
            |s, result, tx| match result {
                Ok(login) => s.background(login.open(tx), Self::finish_sign_in),
                Err(error) => {
                    s.net.authenticating = false;
                    s.error(error);
                }
            },
        );
    }
    #[cfg(target_arch = "wasm32")]
    pub(crate) fn redirect_to_google(&mut self, proof: String, navigate: impl FnOnce() -> bool) {
        // The browser returns the grant to this tab. Never ask the user to paste it.
        self.device.proof = proof;
        if self.device.save().is_err() {
            self.device.proof.clear();
            self.toast("Allow site storage to sign in with Google.");
            return;
        }
        self.remember_link_for_login();
        if !navigate() {
            self.device.proof.clear();
            self.save_device();
            self.show(Panel::Accounts);
            self.toast("The browser could not open the sign-in page.");
        }
    }
    fn exchange(&mut self, code: String) {
        if self.net.authenticating || self.net.ending {
            return;
        }
        if code.trim().is_empty() || self.device.proof.is_empty() {
            self.show(Panel::Accounts);
            self.toast("Start a new Google sign-in.");
            return;
        }
        let api = self.api();
        let proof = self.device.proof.clone();
        self.net.authenticating = true;
        self.background(
            async move { api.exchange(proof, code).await },
            Self::finish_sign_in,
        )
    }
    fn finish_sign_in(&mut self, result: crate::network::Result<(String, String)>, _: &mut Tx) {
        self.net.authenticating = false;
        if !self.device.proof.is_empty() {
            self.device.proof.clear();
            self.save_device();
        }
        match result {
            Ok((session, id)) => {
                self.device.session = session;
                self.switch(id);
                self.identify();
            }
            Err(e) if e.code == 401 => {
                self.show(Panel::Accounts);
                self.toast("Google sign-in expired. Sign in again.");
            }
            Err(e) => self.toast(e.message),
        }
    }
    fn identify(&mut self) {
        let api = self.api();
        self.background(async move { api.identity().await }, |s, r, _| match r {
            Ok(identity) => s.accounts(identity),
            Err(e) => s.error(e),
        })
    }
    fn accounts(&mut self, identity: Identity) {
        self.device.identity = identity;
        if self.current_account().is_some() {
            self.load_account_photo();
        } else {
            let first = self
                .device
                .identity
                .accounts
                .first()
                .map(|a| a.id.clone())
                .unwrap_or_default();
            self.switch(first)
        }
        self.save_device();
    }
    pub fn reorder(&self, id: String) {
        let api = self.api();
        self.background(
            async move { api.order(vec![id]).await },
            |s, r, _| match r {
                Ok(()) => s.identify(),
                Err(e) => s.error(e),
            },
        )
    }
    pub fn switch(&mut self, id: String) {
        self.schedule_busy = false;
        self.scheduled = None;
        self.smart_times.clear();
        if self.net.ending || self.wait_for_files() || self.defer(Transition::Switch(id.clone())) {
            return;
        }
        let mut device = std::mem::take(&mut self.device);
        device.account = id.clone();
        self.navigation.fetch = None;
        let mut net = Connection::default();
        net.wake = self.net.wake.clone();
        net.epoch = self.net.epoch + 1;
        *self = Self {
            images: self.images.take(),
            navigation: std::mem::take(&mut self.navigation),
            side: !device.hide_side,
            device,
            net,
            ..Self::default()
        };
        self.save_device();
        if id.is_empty() {
            self.show(Panel::Accounts);
            return;
        }
        self.load_account_photo();
        self.net.loading = true;
        self.background(
            async move { cache::load(&id).await },
            |s, result, _| match result {
                Ok(mut mail) => {
                    if mail.recover_interrupted_delivery() {
                        s.toast("Check Gmail before you retry the interrupted delivery.");
                        s.net.dirty = true;
                    }
                    s.mail = mail;
                    s.net.loading = false;
                    if s.mail.aliases.is_empty() {
                        s.mail.aliases = vec![s.email().into()]
                    }
                    s.request_folder();
                    s.net.refresh = true;
                }
                Err(()) => s.net.error = "The device could not read the mailbox.".into(),
            },
        );
    }
    pub fn end_session(&mut self, disconnect: bool) {
        if self.net.ending || self.wait_for_files() || self.defer(Transition::End(disconnect)) {
            return;
        }
        let api = self.api();
        let expired = self.net.login_issue == Some(LoginIssue::Expired);
        let id = self.device.account.clone();
        self.net.epoch += 1;
        self.net.socket = None;
        self.net.ending = true;
        self.net.authenticating = false;
        self.net.busy = false;
        self.background(
            async move {
                if disconnect {
                    api.disconnect().await?;
                    Ok(Some(cache::save(&id, None).await))
                } else {
                    if !expired {
                        api.logout().await?;
                    }
                    Ok(None)
                }
            },
            |s, result: Result<_, Failure>, _| {
                s.net.ending = false;
                match result {
                    Ok(Some(cleared)) => {
                        let mut identity = std::mem::take(&mut s.device.identity);
                        identity.accounts.retain(|a| a.id != s.device.account);
                        s.accounts(identity);
                        if cleared.is_err() {
                            s.toast("The device could not delete its local copy.");
                        }
                    }
                    Ok(None) => {
                        let wake = s.net.wake.clone();
                        let images = s.images.take();
                        let navigation = std::mem::take(&mut s.navigation);
                        let persistent = s.device.persistent;
                        let theme = s.device.theme;
                        let block_external_images = s.device.block_external_images;
                        *s = State::demo();
                        s.navigation = navigation;
                        s.navigation.reset();
                        s.device.persistent = persistent;
                        s.device.theme = theme;
                        s.device.block_external_images = block_external_images;
                        s.images = images;
                        crate::demo::load_favicons(s);
                        s.net.wake = wake;
                        s.save_device();
                    }
                    Err(e) => {
                        if s.net.loading {
                            s.switch(s.device.account.clone())
                        }
                        s.error(e)
                    }
                }
            },
        )
    }
    pub(crate) fn error(&mut self, e: Failure) {
        if e.needs_login() {
            self.net.login_issue = Some(if e.code == 401 {
                LoginIssue::Expired
            } else {
                LoginIssue::Revoked
            });
            self.show(Panel::Accounts);
        }
        self.net.error = e.message.clone();
        self.toast(e.message);
    }
    pub fn respond(&mut self, status: &'static str) {
        let Some(event) = self.selected_event().filter(|e| e.id == self.event_id) else {
            return;
        };
        self.respond_to(event.id.clone(), status)
    }
    pub fn respond_to(&mut self, id: String, status: &'static str) {
        if self.pending_rsvp.is_some() {
            return;
        }
        let Some(event) = self
            .agenda
            .events
            .iter()
            .chain(&self.mail.events)
            .chain(&self.agenda.popover)
            .find(|e| e.id == id)
        else {
            return;
        };
        let Some(guest) = event.invitation() else {
            return;
        };
        if guest.response == status {
            return;
        }
        let email = guest.email.clone();
        if self.device.session.is_empty() {
            self.save_response(&id, status);
            return;
        }
        self.pending_rsvp = Some(id.clone());
        let api = self.api();
        self.background(
            async move { api.rsvp(&id, &email, status).await },
            move |s, result, _| {
                let id = s.pending_rsvp.take();
                match result {
                    Ok(()) => {
                        if let Some(id) = id {
                            s.save_response(&id, status);
                            s.dirty();
                        }
                    }
                    Err(e) if e.code == 403 => s.toast(
                        "Google denied the RSVP. Reconnect your account to grant calendar access.",
                    ),
                    Err(e) => s.error(e),
                }
            },
        );
    }
    pub fn request_folder(&mut self) {
        if self.panel == Panel::Event {
            self.back();
        }
        self.net.revision += 1;
        self.net.listing = None;
        if self.sample() {
            if self.folder == Folder::Calendar {
                self.mail.events = crate::demo::events(self.week)
            }
            return;
        }
        if self.device.account.is_empty() {
            return;
        }
        let api = self.api();
        let revision = self.net.revision;
        match self.folder {
            Folder::Calendar => {
                let start = self.week_start();
                let end = self.week_end();
                self.background(
                    async move { api.calendar(start, end).await },
                    move |s, r, _| {
                        if s.net.revision != revision {
                            return;
                        }
                        match r {
                            Ok(v) => {
                                s.mail.events = v;
                                if s.panel == Panel::Event
                                    && s.mail
                                        .events
                                        .get(s.event)
                                        .is_none_or(|e| e.id != s.event_id)
                                {
                                    s.back();
                                }
                                s.dirty()
                            }
                            Err(e) => s.error(e),
                        }
                    },
                )
            }
            Folder::Chat => self.background(async move { api.chats().await }, move |s, r, _| {
                if s.net.revision != revision {
                    return;
                }
                match r {
                    Ok(v) => {
                        s.mail.chats = v;
                        s.dirty()
                    }
                    Err(e) => s.error(e),
                }
            }),
            Folder::Outbox | Folder::Opens | Folder::AutoArchived => self.net.refresh = true,
            folder => {
                let query = if folder == Folder::Search {
                    self.query.clone()
                } else {
                    folder.query().into()
                };
                self.net.listing = Some((Some(query), self.page.clone()));
            }
        }
        (self.net.wake)()
    }
    pub fn refresh(&mut self) {
        self.page.clear();
        self.net.sync_at = 0;
        self.net.retry = 0;
        self.net.refresh = true;
        self.request_folder();
    }
    fn sync(&mut self) {
        let api = self.api();
        let history = self.mail.history.clone();
        let (query, page) = self.net.listing.take().unwrap_or_default();
        let append = !page.is_empty();
        let retry_listing = query.clone().map(|query| (Some(query), page.clone()));
        let rev = self.net.revision;
        let extra = self
            .mail
            .features
            .jobs
            .iter()
            .filter(|j| j.kind == "reminder" && !self.mail.threads.iter().any(|t| t.id == j.thread))
            .map(|j| j.thread.clone())
            .chain(self.mail.recheck.iter().take(25).cloned())
            .collect();
        self.net.busy = true;
        self.net.sync_at = now() + 45;
        self.background(
            async move { api.sync(history, query, page, extra).await },
            move |s, r, _| {
                s.net.busy = false;
                match r {
                    Ok(batch) => {
                        s.net.error.clear();
                        if batch.expired {
                            s.mail.history_gap();
                        }
                        s.mail.merge(batch.threads, &batch.gone);
                        s.cancel_answered_reminders();
                        s.mail.history = batch.history;
                        s.mail.labels = batch.labels;
                        if batch.listed && s.net.revision == rev {
                            if !append {
                                // A linked result may be older than Gmail's first page.
                                s.results.retain(|id| id == &s.active)
                            }
                            s.results.extend(batch.matches);
                            s.page = batch.next;
                        }
                        let me = s.email().to_owned();
                        s.mail.aliases = vec![me.clone()];
                        s.mail
                            .aliases
                            .extend(batch.aliases.into_iter().filter(|a| a != &me));
                        s.reconcile_selection();
                        s.reconcile_reader();
                        s.dirty()
                    }
                    Err(e) => {
                        if s.net.revision == rev {
                            s.net.listing = retry_listing;
                        }
                        s.error(e);
                        s.net.retry = now() + 15;
                    }
                }
            },
        )
    }
    fn flush(&mut self) {
        let Some(p) = self.mail.queue.front().cloned() else {
            return;
        };
        if matches!(p.op, Operation::Deliver { due: None, .. }) && self.mail.sending.is_none() {
            self.mail.sending = Some(p.id);
            self.dirty();
            return;
        }
        let api = self.api();
        let labels = self.mail.labels.clone();
        self.net.flush = true;
        self.background(async move { api.apply(p, labels).await }, |s, result, _| {
            s.net.flush = false;
            s.mail.sending = None;
            match result {
                Ok(delta) => {
                    let sent = s.mail.queue.pop_front();
                    if let Some(d) = delta {
                        if let Some(Pending {
                            op: Operation::Deliver { draft, .. },
                            ..
                        }) = &sent
                            && let Some((due, cancel)) = draft.reminder
                        {
                            s.sent_reminder(d.id.clone(), due, cancel);
                        }
                        if !d.remove.is_empty() || !d.add.is_empty() {
                            s.mail.enqueue(Operation::Labels(d))
                        }
                    }
                    if let Some(Pending {
                        op: Operation::Deliver { save, due, .. },
                        ..
                    }) = sent
                    {
                        s.toast(if save {
                            "Draft saved"
                        } else if due.is_some() {
                            "Send scheduled"
                        } else {
                            "Message sent"
                        });
                    }
                    s.net.error.clear();
                }
                Err(e) if e.retry() || e.needs_login() => {
                    s.net.retry = now() + 15;
                    s.error(e);
                    s.dirty();
                    return;
                }
                Err(e) => {
                    if let Some(p) = s.mail.queue.pop_front() {
                        s.mail.rollback(p.op)
                    }
                    s.error(e);
                }
            }
            s.dirty();
            s.net.refresh = true;
            s.net.sync_at = 0;
        })
    }
    fn signals(&mut self) {
        if self.net.socket.is_none() && now() >= self.net.reconnect {
            let url = format!(
                "{}/events?account={}",
                crate::cache::transport_origin(&self.device.endpoint).replacen("http", "ws", 1),
                self.device.account
            );
            let wake = self.net.wake.clone();
            #[cfg(not(target_vendor = "apple"))]
            let pair = ewebsock::connect_with_wakeup(url, Default::default(), move || wake()).ok();
            #[cfg(target_vendor = "apple")]
            let pair = crate::access::connect(url, self.device.session.clone(), wake);
            self.net.socket = pair;
            self.net.reconnect = now() + 20;
        }
        if let Some((_sender, recv)) = &mut self.net.socket {
            while let Some(msg) = recv.try_recv() {
                match msg {
                    #[cfg(not(target_vendor = "apple"))]
                    WsEvent::Opened => _sender.send(WsMessage::Text(self.device.session.clone())),
                    WsEvent::Message(WsMessage::Text(raw)) => {
                        if let Ok(v) = serde_json::from_str::<Signal>(&raw)
                            && v.account == self.device.account
                        {
                            self.net.refresh = true;
                            if v.event == "reminder.fired" {
                                self.mail.recheck.insert(v.thread);
                                self.net.sync_at = 0;
                            }
                            if matches!(
                                v.event.as_str(),
                                "mail.history" | "autodraft.ready" | "outbox.changed"
                            ) {
                                self.net.sync_at = 0
                            }
                        }
                    }
                    WsEvent::Closed | WsEvent::Error(_) => {
                        self.net.socket = None;
                        break;
                    }
                    _ => (),
                }
            }
        }
    }
    pub fn poll(&mut self, _clock: f64, tx: &mut Tx) -> bool {
        if self.applied_theme != self.device.theme {
            tx.set_color_scheme(self.device.theme);
            self.applied_theme = self.device.theme;
        }
        let mut changed = self.favicons.poll() || self.attachment_images.needs_redraw();
        if self.panel == Panel::Attachment {
            changed |= self.pdf.poll(tx);
        }
        if self.folder == Folder::Calendar
            || self.agenda.date.is_some() && self.agenda_day().is_some()
        {
            let time = now();
            if self.calendar_minute != time / 60 {
                self.calendar_minute = time / 60;
                changed = true;
            }
            tx.wake_after(Duration::from_secs((60 - time % 60) as u64));
        }
        while let Ok(item) = self.net.recv.try_recv() {
            if self.net.epoch == item.epoch {
                (item.update)(self, tx);
                changed = true;
            }
        }
        if !self.net.ending
            && self.net.pending.is_none()
            && !(self.net.login_issue.is_some() && self.panel == Panel::Accounts)
        {
            changed |= self.poll_navigation();
        }
        if !self.notice.is_empty() {
            if now() >= self.until {
                self.notice.clear();
                changed = true
            } else {
                tx.wake_after(Duration::from_secs(1))
            }
        }
        if self.sample() {
            if self
                .mail
                .features
                .jobs
                .iter()
                .any(|j| j.kind == "send" && j.state == "pending" && j.cancel_on_reply)
            {
                self.restore_answered_sends();
            }
            for j in &mut self.mail.features.jobs {
                if j.state == "pending" && j.due <= now() {
                    j.state = if j.kind == "send" { "due" } else { "fired" }.into();
                    if j.kind == "reminder"
                        && let Some(t) = self.mail.threads.iter_mut().find(|t| t.id == j.thread)
                    {
                        t.labels.insert("INBOX".into());
                        if j.cancel_on_reply && t.replied_since(j.created) {
                            j.state = "cancelled".into();
                        } else {
                            t.reminded_at = now();
                        }
                    }
                    changed = true;
                }
                if j.state == "pending" {
                    tx.wake_after(Duration::from_secs((j.due - now()).max(1) as u64))
                }
            }
            if changed {
                self.mail.sort();
            }
            return changed;
        }
        if self.net.loading || self.net.ending || self.device.account.is_empty() {
            return changed;
        }
        tx.wake_after(Duration::from_secs(5));
        if now() < self.net.storage_retry {
            return changed;
        }
        self.persist();
        if !self.net.saving
            && !self.net.flush
            && let Some(transition) = self.net.pending.take()
        {
            match transition {
                Transition::Switch(id) => self.switch(id),
                Transition::SignIn => self.sign_in(),
                Transition::End(disconnect) => self.end_session(disconnect),
            }
            return true;
        }
        if self.net.login_issue.is_some() || now() < self.net.retry {
            return changed;
        }
        self.signals();
        if self.net.busy || self.net.flush {
            return changed;
        }
        if !self.mail.queue.is_empty() {
            if let Some(Pending {
                op: Operation::Deliver { draft, .. },
                ..
            }) = self.mail.queue.front()
                && draft.hold_until > now()
            {
                tx.wake_after(Duration::from_secs(1));
            } else if !self.net.dirty && !self.net.saving {
                self.flush()
            }
        } else if self.net.refresh {
            self.net.refresh = false;
            self.net.busy = true;
            let api = self.api();
            self.background(async move { api.snapshot().await }, |s, r, _| {
                s.net.busy = false;
                match r {
                    Ok(v) if s.mail.queue.is_empty() => {
                        s.mail.features = v;
                        s.cancel_answered_reminders();
                        s.dirty()
                    }
                    Ok(_) => (),
                    Err(e) => s.error(e),
                }
            });
        } else if self.net.listing.is_some()
            || self.net.sync_at <= now()
            || !self.mail.recheck.is_empty()
        {
            if self.net.sync_at <= now() {
                self.net.refresh = true
            }
            self.sync();
            changed = true;
        }
        changed
    }
}
