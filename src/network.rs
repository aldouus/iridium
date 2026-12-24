//! Device-only Gmail, Calendar and Chat transport. The service never proxies the inbox.
use crate::{mail::*, mime};
use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD as B64};
use chrono::{DateTime, Local, NaiveDate, TimeZone};
use futures::{StreamExt, stream};
use iridium_types::{Change, Identity, Snapshot, Tracking};
use reqwest::{Client, RequestBuilder};
use serde::Deserialize;
use serde_json::{Value, json};
use std::collections::{HashMap, HashSet};

mod calendar;
#[cfg(all(test, not(target_arch = "wasm32")))]
mod tests;

pub type Result<T> = std::result::Result<T, Failure>;
#[derive(Debug)]
pub struct Failure {
    pub code: u16,
    pub message: String,
}
impl Failure {
    fn invalid(text: &str) -> Self {
        Self {
            code: 400,
            message: text.into(),
        }
    }
    pub fn retry(&self) -> bool {
        matches!(self.code, 0 | 408 | 429 | 500..=599)
    }
    pub fn needs_login(&self) -> bool {
        matches!(self.code, 401 | 428)
    }
}
impl From<reqwest::Error> for Failure {
    fn from(_: reqwest::Error) -> Self {
        Self {
            code: 0,
            message: "The network is unavailable. Iridium will retry.".into(),
        }
    }
}

#[cfg(any(target_vendor = "apple", all(test, not(target_arch = "wasm32"))))]
pub(crate) use crate::access::send;

#[cfg(not(any(target_vendor = "apple", all(test, not(target_arch = "wasm32")))))]
pub(crate) async fn send(r: RequestBuilder) -> Result<reqwest::Response> {
    Ok(r.send().await?)
}

async fn request(r: RequestBuilder) -> Result<Value> {
    let response = send(r).await?;
    let code = response.status().as_u16();
    if code == 204 {
        return Ok(Value::Null);
    }
    let data = response.bytes().await?;
    let v: Value = serde_json::from_slice(&data).unwrap_or_default();
    if (200..300).contains(&code) {
        if v.is_null() && !data.is_empty() {
            return Err(Failure::invalid("Invalid response."));
        }
        Ok(v)
    } else {
        let message = v["error"]
            .as_str()
            .or_else(|| v["error"]["message"].as_str())
            .map(String::from)
            .unwrap_or_else(|| format!("The request failed ({code})."));
        Err(Failure { code, message })
    }
}
fn parse<T: for<'a> Deserialize<'a>>(v: Value) -> Result<T> {
    serde_json::from_value(v).map_err(|_| Failure::invalid("The server returned invalid data."))
}
fn string(v: &Value) -> String {
    v.as_str().unwrap_or_default().into()
}
fn list(v: &Value) -> &[Value] {
    v.as_array().map_or(&[], Vec::as_slice)
}

#[derive(Clone)]
pub struct Api {
    pub base: String,
    pub session: String,
    pub account: String,
    client: Client,
    gmail: String,
    calendar_url: String,
    chat_url: String,
    access: String,
}
impl Api {
    pub fn new(base: String, session: String, account: String) -> Self {
        #[cfg(not(target_arch = "wasm32"))]
        let client = {
            let builder = Client::builder().timeout(std::time::Duration::from_secs(35));
            #[cfg(any(target_vendor = "apple", test))]
            let builder = builder.redirect(crate::access::redirects());
            builder.build().unwrap()
        };
        #[cfg(target_arch = "wasm32")]
        let client = Client::new();
        Self {
            base,
            session,
            account,
            client,
            access: String::new(),
            gmail: "https://gmail.googleapis.com/gmail/v1/users/me".into(),
            calendar_url: "https://www.googleapis.com/calendar/v3".into(),
            chat_url: "https://chat.googleapis.com/v1".into(),
        }
    }
    fn server(&self, method: reqwest::Method, path: &str) -> RequestBuilder {
        let origin = crate::cache::transport_origin(&self.base);
        let r = self.client.request(method, format!("{origin}{path}"));
        if self.session.is_empty() {
            r
        } else {
            r.bearer_auth(&self.session)
        }
    }
    pub fn external_image(&self, url: &str) -> RequestBuilder {
        self.server(reqwest::Method::POST, "/images")
            .json(&json!({"url": url}))
    }

    pub async fn begin(&self, redirect: Option<&str>) -> Result<(String, String)> {
        let v = request(
            self.server(reqwest::Method::POST, "/auth/start")
                .json(&json!({"native":redirect.is_some(), "redirect":redirect})),
        )
        .await?;
        let url = string(&v["url"]);
        let proof = string(&v["proof"]);
        if !url.starts_with("https://accounts.google.com/o/oauth2/v2/auth?") || proof.is_empty() {
            return Err(Failure::invalid("Iridium could not start Google sign-in."));
        }
        Ok((url, proof))
    }
    pub async fn exchange(&self, proof: String, code: String) -> Result<(String, String)> {
        let v = request(
            self.server(reqwest::Method::POST, "/auth/exchange")
                .json(&json!({"code":code.trim(),"proof":proof})),
        )
        .await?;
        Ok((string(&v["session"]), string(&v["account"])))
    }
    pub async fn identity(&self) -> Result<Identity> {
        parse(request(self.server(reqwest::Method::GET, "/session")).await?)
    }
    pub async fn logout(&self) -> Result<()> {
        request(self.server(reqwest::Method::DELETE, "/session")).await?;
        Ok(())
    }
    pub async fn disconnect(&self) -> Result<()> {
        request(self.server(reqwest::Method::DELETE, &self.path(""))).await?;
        Ok(())
    }
    pub async fn order(&self, ids: Vec<String>) -> Result<()> {
        request(
            self.server(reqwest::Method::PUT, "/accounts/order")
                .json(&ids),
        )
        .await?;
        Ok(())
    }
    fn path(&self, suffix: &str) -> String {
        format!("/accounts/{}{suffix}", self.account)
    }
    pub async fn snapshot(&self) -> Result<Snapshot> {
        parse(request(self.server(reqwest::Method::GET, &self.path(""))).await?)
    }
    pub async fn scheduled(&self, id: &str) -> Result<Draft> {
        parse(
            request(
                self.server(reqwest::Method::POST, &self.path("/scheduled"))
                    .json(id),
            )
            .await?,
        )
    }
    pub async fn change(&self, op: &Change) -> Result<()> {
        request(self.server(reqwest::Method::POST, &self.path("")).json(op)).await?;
        Ok(())
    }
    async fn authorize(&mut self) -> Result<()> {
        let token: iridium_types::Access =
            parse(request(self.server(reqwest::Method::POST, &self.path("/access"))).await?)?;
        self.access = token.token;
        Ok(())
    }
    fn get(&self, path: &str) -> RequestBuilder {
        self.client
            .get(format!("{}{path}", self.gmail))
            .bearer_auth(&self.access)
    }
    fn post(&self, path: &str) -> RequestBuilder {
        self.client
            .post(format!("{}{path}", self.gmail))
            .bearer_auth(&self.access)
    }
    async fn aliases(&self) -> Result<Vec<String>> {
        let v = request(self.get("/settings/sendAs")).await?;
        Ok(list(&v["sendAs"])
            .iter()
            .filter(|a| a["verificationStatus"] == "accepted" || a["isPrimary"] == true)
            .map(|a| string(&a["sendAsEmail"]))
            .collect())
    }
    async fn labels(&self) -> Result<HashMap<String, String>> {
        let v = request(self.get("/labels")).await?;
        Ok(list(&v["labels"])
            .iter()
            .map(|l| {
                let id = string(&l["id"]);
                let name = if l["type"] == "system" {
                    id.clone()
                } else {
                    string(&l["name"])
                };
                (id, name)
            })
            .collect())
    }
    // A link can point outside both the local cache and the first page of search results.
    pub async fn linked_thread(mut self, id: &str) -> Result<Thread> {
        self.authorize().await?;
        let labels = self.labels().await?;
        self.thread(id, &labels).await
    }
    async fn thread(&self, id: &str, labels: &HashMap<String, String>) -> Result<Thread> {
        let mut data = request(
            self.get(&format!("/threads/{id}"))
                .query(&[("format", "full")]),
        )
        .await?;
        // Gmail can store even a message body or calendar alternative as a separate part.
        // Hydrate those parts before resolving content IDs and selecting the display body.
        let mut incomplete = HashSet::new();
        if let Some(messages) = data["messages"].as_array_mut() {
            for message in messages {
                let message_id = string(&message["id"]);
                let mut pending = vec![&mut message["payload"]];
                let mut budget = 4 * 1024 * 1024;
                let mut count = 0;
                while let Some(part) = pending.pop() {
                    let size = part["body"]["size"].as_u64().unwrap_or(0);
                    let mime = part_type(part);
                    let name = string(&part["filename"]);
                    if size <= budget
                        && count < 12
                        && (mime::calendar_part(&mime, &name) && size <= 1024 * 1024
                            || name.is_empty()
                                && matches!(mime.as_str(), "text/html" | "text/plain"))
                        && let Some(id) = part["body"]["attachmentId"].as_str()
                        && !id.is_empty()
                        && part["body"]["data"].as_str().is_none_or(str::is_empty)
                    {
                        let mut file = File {
                            message: message_id.clone(),
                            attachment: id.into(),
                            ..File::default()
                        };
                        count += 1;
                        budget -= size;
                        if self.download_part(&mut file).await.is_ok() && !file.data.is_empty() {
                            part["body"]["data"] = Value::String(file.data.to_string());
                            if name.is_empty() && !mime::calendar_part(&mime, &name) {
                                part["body"]["attachmentId"] = Value::Null;
                            }
                        } else {
                            // Keep the usable parts and retry when the user reopens the thread.
                            incomplete.insert(message_id.clone());
                        }
                    }
                    if let Some(children) = part.get_mut("parts").and_then(Value::as_array_mut) {
                        pending.extend(children);
                    }
                }
            }
        }
        let mut t = decode_thread(&data, labels)?;
        for m in &mut t.messages {
            m.incomplete = incomplete.contains(&m.id);
            for f in &mut m.files {
                if f.mime.starts_with("image/")
                    && f.size <= 4 * 1024 * 1024
                    && f.data.is_empty()
                    && !f.attachment.is_empty()
                {
                    let _ = self.download_part(f).await;
                }
            }
        }
        Ok(t)
    }
    async fn history(&self, from: &str) -> Result<(HashSet<String>, String)> {
        let mut ids = HashSet::new();
        let mut page = String::new();
        loop {
            let mut r = self.get("/history").query(&[("startHistoryId", from)]);
            if !page.is_empty() {
                r = r.query(&[("pageToken", &page)])
            }
            let v = request(r).await?;
            for entry in list(&v["history"]) {
                for key in [
                    "messages",
                    "labelsAdded",
                    "labelsRemoved",
                    "messagesAdded",
                    "messagesDeleted",
                ] {
                    for m in list(&entry[key]) {
                        if let Some(id) =
                            m["threadId"].as_str().or(m["message"]["threadId"].as_str())
                        {
                            ids.insert(id.into());
                        }
                    }
                }
            }
            page = string(&v["nextPageToken"]);
            if page.is_empty() {
                return Ok((ids, string(&v["historyId"])));
            }
        }
    }

    pub async fn sync(
        mut self,
        mut history: String,
        query: Option<String>,
        page: String,
        extra: Vec<String>,
    ) -> Result<Batch> {
        self.authorize().await?;
        let (labels, aliases) = futures::join!(self.labels(), self.aliases());
        let labels = labels?;
        let mut ids: HashSet<String> = extra.into_iter().collect();
        let mut matches = Vec::new();
        let mut next = String::new();
        let mut expired = false;
        if !history.is_empty() {
            match self.history(&history).await {
                Ok((changed, latest)) => {
                    ids.extend(changed);
                    history = latest
                }
                Err(e) if e.code == 404 => {
                    history.clear();
                    expired = true;
                }
                Err(e) => return Err(e),
            }
        }
        let initial = history.is_empty();
        if initial {
            history = string(&request(self.get("/profile")).await?["historyId"])
        }
        if initial || query.is_some() {
            let q = query.as_deref().unwrap_or("in:inbox");
            let mut r = self.get("/threads").query(&[
                ("maxResults", "50"),
                ("q", q),
                ("includeSpamTrash", "true"),
            ]);
            if !page.is_empty() {
                r = r.query(&[("pageToken", &page)])
            }
            let v = request(r).await?;
            next = string(&v["nextPageToken"]);
            matches = list(&v["threads"])
                .iter()
                .map(|t| string(&t["id"]))
                .collect();
            ids.extend(matches.iter().cloned());
        }
        let mut threads = vec![];
        let mut gone = vec![];
        let mut results = stream::iter(ids)
            .map(|id| async {
                let result = self.thread(&id, &labels).await;
                (id, result)
            })
            .buffer_unordered(5);
        while let Some((id, result)) = results.next().await {
            match result {
                Ok(t) => threads.push(t),
                Err(err) if err.code == 404 => gone.push(id),
                Err(err) => return Err(err),
            }
        }
        drop(results);
        Ok(Batch {
            threads,
            gone,
            expired,
            history,
            labels,
            aliases: aliases.unwrap_or_default(),
            matches,
            next,
            listed: query.is_some(),
        })
    }

    pub async fn download(&mut self, file: &mut File) -> Result<()> {
        if !file.data.is_empty() {
            return Ok(());
        }
        if self.access.is_empty() {
            self.authorize().await?
        }
        self.download_part(file).await
    }
    async fn download_part(&self, file: &mut File) -> Result<()> {
        let v = request(self.get(&format!(
            "/messages/{}/attachments/{}",
            file.message, file.attachment
        )))
        .await?;
        file.data = string(&v["data"]).trim_end_matches('=').into();
        Ok(())
    }

    async fn modify(&self, delta: &Delta, labels: &HashMap<String, String>) -> Result<()> {
        fn lookup(labels: &HashMap<String, String>, name: &str) -> Option<String> {
            if matches!(name, "INBOX" | "UNREAD" | "STARRED" | "SPAM" | "IMPORTANT") {
                return Some(name.to_owned());
            }
            labels
                .iter()
                .find(|(_, n)| n.eq_ignore_ascii_case(name))
                .map(|(id, _)| id.clone())
        }
        let path = format!("/threads/{}", delta.id);
        let mut add = vec![];
        let mut remove = vec![];
        let mut refreshed = None;
        for name in &delta.add {
            if name == "TRASH" {
                continue;
            }
            if let Some(id) = lookup(labels, name) {
                add.push(id)
            } else {
                let created = request(self.post("/labels").json(&json!({"name":name}))).await;
                match created {
                    Ok(v) => add.push(string(&v["id"])),
                    Err(e) if e.code == 409 => {
                        let all = self.labels().await?;
                        add.push(lookup(&all, name).ok_or(e)?);
                        refreshed = Some(all);
                    }
                    Err(e) => return Err(e),
                }
            }
        }
        for name in &delta.remove {
            if name == "TRASH" {
                continue;
            }
            if let Some(id) = lookup(labels, name) {
                remove.push(id);
                continue;
            }
            // An earlier queued edit may have created this label since the last sync.
            let all = match &refreshed {
                Some(all) => all,
                None => refreshed.insert(self.labels().await?),
            };
            if let Some(id) = lookup(all, name) {
                remove.push(id);
            }
        }
        if delta.remove.iter().any(|n| n == "TRASH") {
            request(self.post(&format!("{path}/untrash"))).await?;
        }
        if !add.is_empty() || !remove.is_empty() {
            request(
                self.post(&format!("{path}/modify"))
                    .json(&json!({"addLabelIds":add,"removeLabelIds":remove})),
            )
            .await?;
        }
        if delta.add.iter().any(|n| n == "TRASH") {
            request(self.post(&format!("{path}/trash"))).await?;
        }
        Ok(())
    }

    async fn tracking(&self, d: &Draft, id: &str, target: Option<String>) -> Result<String> {
        let link = Tracking {
            message: id.into(),
            thread: d.thread.clone(),
            recipient: d.to.clone(),
            target,
        };
        let v = request(
            self.server(reqwest::Method::POST, &self.path("/links"))
                .json(&link),
        )
        .await?;
        Ok(format!("{}{}", self.base, string(&v["path"])))
    }

    async fn draft_id(&self, message: &str) -> Result<String> {
        let mut page = String::new();
        loop {
            let mut r = self.get("/drafts").query(&[("maxResults", "500")]);
            if !page.is_empty() {
                r = r.query(&[("pageToken", &page)])
            }
            let v = request(r).await?;
            if let Some(d) = list(&v["drafts"])
                .iter()
                .find(|d| d["message"]["id"] == message)
            {
                return Ok(string(&d["id"]));
            }
            page = string(&v["nextPageToken"]);
            if page.is_empty() {
                return Err(Failure::invalid(
                    "This draft changed in Gmail. Review it before you retry.",
                ));
            }
        }
    }

    pub async fn apply(
        mut self,
        job: Pending,
        labels: HashMap<String, String>,
    ) -> Result<Option<Delta>> {
        let id = job.id;
        match job.op {
            Operation::Unsubscribe { url } => {
                if !url.starts_with("https://") {
                    return Err(Failure::invalid("Invalid unsubscribe link."));
                }
                let response = self
                    .client
                    .post(url)
                    .header("Content-Type", "application/x-www-form-urlencoded")
                    .body("List-Unsubscribe=One-Click")
                    .send()
                    .await?;
                if !response.status().is_success() {
                    return Err(Failure {
                        code: response.status().as_u16(),
                        message: "The unsubscribe request failed.".into(),
                    });
                }
            }
            Operation::Service(change) => self.change(&change).await?,
            Operation::Labels(delta) => {
                self.authorize().await?;
                self.modify(&delta, &labels).await?
            }
            Operation::Deliver {
                mut draft,
                save,
                due,
                archive,
            } => {
                let mid = format!("{id}@iridium.local");
                for file in &mut draft.files {
                    self.download(file).await?;
                }
                let mut links = HashMap::new();
                let mut pixel = None;
                if draft.track && !save {
                    pixel = Some(self.tracking(&draft, &mid, None).await?);
                    for url in mime::links(&draft.body) {
                        if !links.contains_key(url) {
                            links.insert(
                                url.into(),
                                self.tracking(&draft, &mid, Some(url.into())).await?,
                            );
                        }
                    }
                }
                let raw = mime::encode(&draft, &mid, &links, pixel.as_deref())
                    .map_err(Failure::invalid)?;
                if let Some(due) = due {
                    self.change(&Change::Schedule {
                        id,
                        editor: Some(
                            serde_json::to_string(&draft)
                                .map_err(|_| Failure::invalid("Cannot save this draft."))?,
                        ),
                        cancel_on_reply: draft.schedule_mode.unwrap_or(true)
                            && !draft.thread.is_empty(),
                        created: draft.scheduled_at,
                        thread: draft.thread,
                        due,
                        raw: Some(raw),
                    })
                    .await?;
                    return Ok(None);
                }
                self.authorize().await?;
                let mut message = json!({"raw":raw});
                if !draft.thread.is_empty() {
                    message["threadId"] = json!(draft.thread)
                }
                let req = if !draft.gmail_message.is_empty() {
                    let id = self.draft_id(&draft.gmail_message).await?;
                    let body = json!({"id":id,"message":message});
                    if save {
                        self.client
                            .put(format!("{}/drafts/{id}", self.gmail))
                            .bearer_auth(&self.access)
                            .json(&body)
                    } else {
                        self.post("/drafts/send").json(&body)
                    }
                } else if save {
                    self.post("/drafts").json(&json!({"message":message}))
                } else {
                    self.post("/messages/send").json(&message)
                };
                // A timeout can occur after Gmail accepted the message. Ask for review instead of resending.
                let response = request(req).await.map_err(|e| {
                    if matches!(e.code, 0 | 408 | 500..=599) {
                        Failure::invalid("Delivery is uncertain. Check Gmail before you retry.")
                    } else {
                        e
                    }
                })?;
                if (archive || draft.reminder.is_some()) && !save {
                    let thread = string(&response["threadId"]);
                    if !thread.is_empty() {
                        return Ok(Some(Delta {
                            id: thread,
                            add: vec![],
                            remove: if archive || draft.reminder.is_some() {
                                vec!["INBOX".into()]
                            } else {
                                vec![]
                            },
                        }));
                    }
                }
            }
        }
        Ok(None)
    }

    async fn pages(&self, url: &str, field: &str, params: &[(&str, &str)]) -> Result<Vec<Value>> {
        let mut page = String::new();
        let mut rows = Vec::new();
        loop {
            let mut req = self.client.get(url).bearer_auth(&self.access).query(params);
            if !page.is_empty() {
                req = req.query(&[("pageToken", &page)]);
            }
            let mut data = request(req).await?;
            if let Some(items) = data[field].as_array_mut() {
                rows.append(items);
            }
            page = string(&data["nextPageToken"]);
            if page.is_empty() {
                return Ok(rows);
            }
        }
    }
    pub async fn calendar(mut self, start: i64, end: i64) -> Result<Vec<Event>> {
        self.authorize().await?;
        let iso = |v| DateTime::from_timestamp(v, 0).unwrap().to_rfc3339();
        let url = format!("{}/calendars/primary/events", self.calendar_url);
        let events = async {
            self.pages(
                &url,
                "items",
                &[
                    ("singleEvents", "true"),
                    ("orderBy", "startTime"),
                    ("timeMin", &iso(start)),
                    ("timeMax", &iso(end)),
                    ("maxResults", "250"),
                ],
            )
            .await
        };
        let (data, palette, primary) = futures::join!(
            events,
            self.calendar_info("colors"),
            self.calendar_info("users/me/calendarList/primary")
        );
        let data = data?;
        Ok(data
            .iter()
            .filter(|v| v["status"] != "cancelled")
            .map(|v| calendar::decode(v, &palette, &primary))
            .collect())
    }
    pub async fn chats(mut self) -> Result<Vec<(String, String)>> {
        self.authorize().await?;
        let data = self
            .pages(
                &format!("{}/spaces", self.chat_url),
                "spaces",
                &[("pageSize", "100")],
            )
            .await?;
        Ok(stream::iter(data)
            .map(|v| {
                let name = string(&v["name"]);
                let req = self
                    .client
                    .get(format!("{}/{name}/messages", self.chat_url))
                    .query(&[("pageSize", "1"), ("orderBy", "createTime desc")])
                    .bearer_auth(&self.access);
                async move {
                    let preview = match request(req).await {
                        Ok(latest) => string(&latest["messages"][0]["text"]),
                        Err(_) => "The latest message is unavailable.".into(),
                    };
                    (v["displayName"].as_str().unwrap_or(&name).into(), preview)
                }
            })
            .buffered(4)
            .collect()
            .await)
    }
}

fn event_time(v: &Value) -> i64 {
    if let Some(d) = v["dateTime"]
        .as_str()
        .and_then(|d| DateTime::parse_from_rfc3339(d).ok())
    {
        return d.timestamp();
    }
    string(&v["date"])
        .parse::<NaiveDate>()
        .ok()
        .and_then(|d| {
            Local
                .from_local_datetime(&d.and_hms_opt(0, 0, 0)?)
                .earliest()
        })
        .map_or(0, |v| v.timestamp())
}

pub struct Batch {
    pub threads: Vec<Thread>,
    pub gone: Vec<String>,
    pub expired: bool,
    pub history: String,
    pub labels: HashMap<String, String>,
    pub aliases: Vec<String>,
    pub matches: Vec<String>,
    pub next: String,
    pub listed: bool,
}

fn part_type(v: &Value) -> String {
    v["mimeType"]
        .as_str()
        .unwrap_or_default()
        .split(';')
        .next()
        .unwrap_or_default()
        .trim()
        .to_ascii_lowercase()
}

#[derive(Default)]
struct Body {
    html: String,
    ids: HashMap<String, usize>,
    cancellations: HashSet<usize>,
}

fn cancel_method(v: &Value) -> bool {
    let types = list(&v["headers"])
        .iter()
        .filter(|h| {
            h["name"]
                .as_str()
                .is_some_and(|s| s.eq_ignore_ascii_case("Content-Type"))
        })
        .filter_map(|h| h["value"].as_str())
        .chain(v["mimeType"].as_str());
    types.flat_map(|t| t.split(';').skip(1)).any(|part| {
        part.split_once('=').is_some_and(|(name, value)| {
            name.trim().eq_ignore_ascii_case("method")
                && value
                    .trim()
                    .trim_matches('"')
                    .eq_ignore_ascii_case("cancel")
        })
    })
}

fn parts(v: &Value, m: &mut Letter, body: &mut Body) {
    let mime = part_type(v);
    let name = string(&v["filename"]);
    let data = string(&v["body"]["data"]).trim_end_matches('=').to_owned();
    let attachment = string(&v["body"]["attachmentId"]);
    let calendar = mime::calendar_part(&mime, &name);
    let pdf = mime::pdf_type(&mime);
    if !name.is_empty() || !attachment.is_empty() || mime.starts_with("image/") || pdf || calendar {
        if calendar && cancel_method(v) {
            body.cancellations.insert(m.files.len());
        }
        if mime.starts_with("image/") {
            for h in list(&v["headers"]) {
                if string(&h["name"]).eq_ignore_ascii_case("Content-ID") {
                    let id = string(&h["value"]);
                    body.ids
                        .insert(id.trim().trim_matches(['<', '>']).to_owned(), m.files.len());
                }
            }
        }
        m.files.push(File {
            name: if calendar && name.is_empty() {
                "invite.ics".into()
            } else if pdf && name.is_empty() {
                "attachment.pdf".into()
            } else if name.is_empty() {
                "attachment".into()
            } else {
                name
            },
            mime,
            data: data.into(),
            attachment,
            message: m.id.clone(),
            size: v["body"]["size"].as_u64().unwrap_or_default(),
        });
    } else if let Ok(bytes) = B64.decode(data) {
        let encoding = list(&v["headers"])
            .iter()
            .find(|h| {
                h["name"]
                    .as_str()
                    .is_some_and(|n| n.eq_ignore_ascii_case("Content-Type"))
            })
            .and_then(|h| h["value"].as_str())
            .and_then(|value| {
                value.split(';').find_map(|part| {
                    let (key, label) = part.split_once('=')?;
                    if !key.trim().eq_ignore_ascii_case("charset") {
                        return None;
                    }
                    encoding_rs::Encoding::for_label(label.trim().trim_matches('"').as_bytes())
                })
            })
            .unwrap_or(encoding_rs::UTF_8);
        let (text, _, _) = encoding.decode(&bytes);
        match mime.as_str() {
            "text/plain" => m.body.push_str(&text),
            "text/html" => body.html.push_str(&text),
            _ => (),
        }
    }
    for part in list(&v["parts"]) {
        parts(part, m, body)
    }
}

fn decode_thread(v: &Value, labels: &HashMap<String, String>) -> Result<Thread> {
    let mut t = Thread {
        id: string(&v["id"]),
        ..Thread::default()
    };
    for msg in list(&v["messages"]) {
        let header = |name: &str| {
            list(&msg["payload"]["headers"])
                .iter()
                .find(|h| {
                    h["name"]
                        .as_str()
                        .is_some_and(|n| n.eq_ignore_ascii_case(name))
                })
                .map(|h| string(&h["value"]))
                .unwrap_or_default()
        };
        let mut m = Letter {
            id: string(&msg["id"]),
            from: header("From"),
            to: header("To"),
            cc: header("Cc"),
            bcc: header("Bcc"),
            in_reply_to: header("In-Reply-To"),
            reply_to: header("Reply-To"),
            subject: header("Subject"),
            reference: header("Message-ID"),
            references: header("References"),
            unsubscribe: header("List-Unsubscribe"),
            one_click: header("List-Unsubscribe-Post")
                .to_lowercase()
                .contains("one-click"),
            date: string(&msg["internalDate"]).parse::<i64>().unwrap_or(0) / 1000,
            ..Letter::default()
        };
        for label in list(&msg["labelIds"]).iter().filter_map(Value::as_str) {
            m.sent |= label == "SENT";
            m.draft |= label == "DRAFT";
            t.labels
                .insert(labels.get(label).cloned().unwrap_or_else(|| label.into()));
        }
        // Keep the original correspondent and message for replies and previews.
        if list(&v["messages"]).len() > 1
            && m.from.contains(iridium_types::REMINDER_FROM)
            && !header(iridium_types::REMINDER_HEADER).is_empty()
        {
            t.reminded_at = t.reminded_at.max(m.date);
            continue;
        }
        let mut body = Body::default();
        parts(&msg["payload"], &mut m, &mut body);
        let Body {
            html,
            ids,
            cancellations,
        } = body;
        m.invitations = mime::invitations(&m, &ids);
        for invite in &mut m.invitations {
            invite.cancelled |= invite.parts.iter().any(|i| cancellations.contains(i));
        }
        mime::layout::decode(&html, &ids, &mut m);
        if m.body.is_empty() && m.inline.as_ref().is_none_or(Vec::is_empty) {
            m.body = mime::html_to_text(&html)
        }
        if !html.is_empty() {
            m.links = mime::anchor_urls(&html, &m.body);
        }
        t.snippet = mime::html_to_text(&string(&msg["snippet"]))
            .split_whitespace()
            .collect::<Vec<_>>()
            .join(" ");
        if m.body.is_empty() && m.inline.as_ref().is_none_or(Vec::is_empty) {
            m.body = t.snippet.clone()
        }
        t.messages.push(m);
    }
    if t.messages.is_empty() {
        return Err(Failure::invalid("The conversation has no messages."));
    }
    Ok(t)
}
