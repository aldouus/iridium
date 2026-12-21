use crate::{Error, Result, Server, Service, now};
use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD as B64};
use iridium_types::{REMINDER_FROM, REMINDER_HEADER};
use mail_builder::MessageBuilder;
use serde_json::{Value, json};
use tokio::{
    sync::watch,
    time::{Duration, interval},
};

pub async fn run(s: Server, mut stop: watch::Receiver<bool>) {
    let mut timer = interval(Duration::from_secs(15));
    loop {
        tokio::select! {
            _=stop.changed()=>break,
            _=timer.tick()=>if tick(&s).await.is_err(){eprintln!("The job queue failed.")}
        }
    }
}

#[derive(sqlx::FromRow)]
struct Work {
    account: String,
    id: String,
    kind: String,
    thread: String,
    mode: String,
    created: i64,
    cancel_on_reply: bool,
    raw: Option<Vec<u8>>,
    draft: String,
}

pub async fn tick(s: &Server) -> Result<()> {
    let time = now();
    for table in ["challenges", "grants", "sessions", "links"] {
        sqlx::query(&format!("DELETE FROM {table} WHERE expires<=?"))
            .bind(time)
            .execute(&s.db)
            .await?;
    }
    // SQLite chooses and reserves each job in a single write. No lock spans an HTTP request.
    for _ in 0..100 {
        let Some(work)=sqlx::query_as::<_,Work>("UPDATE jobs SET state='running',updated=? WHERE rowid=(
            SELECT rowid FROM jobs WHERE state='pending' AND due<=? ORDER BY due,rowid LIMIT 1) RETURNING *")
            .bind(time).bind(time).fetch_optional(&s.db).await? else{break};
        let (mut state, draft) = work.execute(s).await.unwrap_or(("failed", None));
        if work.kind == "send" && work.mode == "editable" && state == "failed" {
            state = "restored";
        }
        sqlx::query("UPDATE jobs SET state=?,updated=?,raw=CASE WHEN ?='restored' THEN raw ELSE NULL END,draft=coalesce(?,draft) WHERE account=? AND id=? AND state='running'")
            .bind(state).bind(now()).bind(state).bind(draft).bind(&work.account).bind(&work.id).execute(&s.db).await?;
        let event = match state {
            "ready" => "autodraft.ready",
            "fired" => "reminder.fired",
            _ if work.kind == "send" => "outbox.changed",
            _ => "account.changed",
        };
        s.notify(&work.account, event, &work.thread);
    }
    if !s.config.topic.is_empty() {
        let ids: Vec<String> =
            sqlx::query_scalar("SELECT id FROM accounts WHERE watch_until<=? LIMIT 10")
                .bind(time)
                .fetch_all(&s.db)
                .await?;
        for id in ids {
            if let Ok(access) = s.access(&id).await {
                let _ = s.watch(&id, &access.token).await;
            }
        }
    }
    Ok(())
}

fn metadata<'a>(message: &'a Value, name: &str) -> Option<&'a str> {
    message["payload"]["headers"].as_array()?.iter().find(|h| {
        h["name"]
            .as_str()
            .is_some_and(|n| n.eq_ignore_ascii_case(name))
    })?["value"]
        .as_str()
        .filter(|v| !v.contains(['\r', '\n']))
}

impl Work {
    async fn send(&self, s: &Service, token: &str) -> Result<(&'static str, Option<String>)> {
        let base = &s.config.gmail;
        let bytes = self.raw.as_ref().ok_or(Error::Internal)?;
        let raw = s
            .vault
            .open(&format!("send/{}/{}", self.account, self.id), bytes)?;
        let raw = if self.mode == "editable" {
            serde_json::from_str::<crate::features::Scheduled>(&raw)
                .map_err(|_| Error::Internal)?
                .raw
        } else {
            raw
        };
        let mut message = json!({"raw":raw});
        if !self.thread.is_empty() {
            message["threadId"] = json!(self.thread)
        }
        let result = s
            .http
            .post(format!("{base}/messages/send"))
            .bearer_auth(token)
            .json(&message)
            .send()
            .await;
        let state = match result {
            Ok(r) if r.status().is_success() => "sent",
            Ok(r)
                if r.status().is_client_error()
                    && r.status() != reqwest::StatusCode::REQUEST_TIMEOUT =>
            {
                "failed"
            }
            // A broken connection or upstream error cannot prove Gmail rejected the send.
            _ => "uncertain",
        };
        Ok((state, None))
    }
    async fn execute(&self, s: &Service) -> Result<(&'static str, Option<String>)> {
        if self.kind == "send" && self.raw.is_none() {
            return Ok(("due", None));
        }
        let token = s.access(&self.account).await?.token;
        let base = &s.config.gmail;
        if self.kind == "send" && !self.cancel_on_reply {
            return self.send(s, &token).await;
        }
        if !self
            .thread
            .bytes()
            .all(|b| b.is_ascii_alphanumeric() || b == b'-' || b == b'_')
        {
            return Err(Error::Bad("Invalid thread."));
        }
        let thread: Value = s
            .http
            .get(format!("{base}/threads/{}", self.thread))
            .query(&[("format", "metadata")])
            .bearer_auth(&token)
            .send()
            .await?
            .error_for_status()?
            .json()
            .await?;
        let messages = thread["messages"].as_array().ok_or(Error::Upstream)?;
        let has = |m: &Value, label: &str| {
            m["labelIds"]
                .as_array()
                .is_some_and(|l| l.iter().any(|v| v == label))
        };
        let notification = |m: &Value| {
            metadata(m, REMINDER_HEADER).is_some()
                && metadata(m, "From").is_some_and(|v| v.contains(REMINDER_FROM))
        };
        let key = crate::secrets::digest(&format!("{}/{}", self.account, self.id));
        // A restart can replay a job after insertion but before the SQLite update.
        if self.kind == "reminder"
            && messages
                .iter()
                .any(|m| notification(m) && metadata(m, REMINDER_HEADER) == Some(key.as_str()))
        {
            return Ok(("fired", None));
        }
        if self.cancel_on_reply {
            let replied = messages.iter().any(|m| {
                !has(m, "SENT")
                    && !has(m, "DRAFT")
                    && !notification(m)
                    && m["internalDate"]
                        .as_str()
                        .and_then(|v| v.parse::<i64>().ok())
                        .is_some_and(|t| t / 1000 > self.created)
            });
            if replied {
                return Ok((
                    if self.kind == "send" {
                        "restored"
                    } else {
                        "cancelled"
                    },
                    None,
                ));
            }
        }
        if self.kind == "send" {
            return self.send(s, &token).await;
        }
        let last = messages
            .iter()
            .rev()
            .find(|m| !has(m, "DRAFT") && !notification(m))
            .ok_or(Error::Upstream)?;
        let header = |name: &str| metadata(last, name);
        if self.kind == "reminder" {
            let recipient: String = sqlx::query_scalar("SELECT email FROM accounts WHERE id=?")
                .bind(&self.account)
                .fetch_one(&s.db)
                .await?;
            let parent = header("Message-ID")
                .map(|v| v.trim().trim_matches(['<', '>']))
                .filter(|v| {
                    !v.is_empty() && !v.contains(['<', '>']) && !v.contains(char::is_whitespace)
                })
                .ok_or(Error::Upstream)?;
            let bytes = MessageBuilder::new()
                .from(("Iridium Reminder", REMINDER_FROM))
                .to(recipient.as_str())
                .subject(header("Subject").unwrap_or_default())
                .message_id(format!("reminder.{key}@iridium.invalid"))
                .header(REMINDER_HEADER, mail_builder::headers::raw::Raw::new(key))
                .in_reply_to(parent)
                .references(parent)
                .text_body("You asked Iridium to remind you about this conversation.")
                .write_to_vec()
                .map_err(|_| Error::Internal)?;
            // Insert, never send. Gmail assigns the arrival time and inbox position.
            let inserted: Value = s
                .http
                .post(format!("{base}/messages"))
                .query(&[("internalDateSource", "receivedTime")])
                .bearer_auth(&token)
                .json(&json!({"raw":B64.encode(bytes),"threadId":self.thread,"labelIds":["INBOX"]}))
                .send()
                .await?
                .error_for_status()?
                .json()
                .await?;
            if inserted["threadId"] != self.thread {
                return Err(Error::Upstream);
            }
            return Ok(("fired", None));
        }
        let to = header("Reply-To")
            .or_else(|| header("From"))
            .ok_or(Error::Upstream)?;
        let source = format!("To: {to}\r\n\r\n");
        let msg = mail_parser::MessageParser::default()
            .parse(source.as_bytes())
            .ok_or(Error::Upstream)?;
        let recipient = msg
            .to()
            .and_then(|a| a.first())
            .and_then(|a| a.address())
            .ok_or(Error::Upstream)?;
        let intro = match self.mode.as_str() {
            "follow-up" => "I wanted to follow up on this.",
            "scheduling" => "What time would work best for you?",
            _ => "Thanks for your message.",
        };
        let mut mail = MessageBuilder::new()
            .to(recipient)
            .subject(header("Subject").unwrap_or_default())
            .text_body(format!("Hi,\n\n{intro}\n\n"));
        if let Some(id) = header("Message-ID") {
            let id = id.trim_matches(['<', '>']);
            mail = mail.in_reply_to(id).references(id);
        }
        let raw = B64.encode(mail.write_to_vec().map_err(|_| Error::Internal)?);
        let request = if self.draft.is_empty() {
            s.http.post(format!("{base}/drafts"))
        } else {
            s.http.put(format!("{base}/drafts/{}", self.draft))
        };
        let draft: Value = request
            .bearer_auth(token)
            .json(&json!({"message":{"raw":raw,"threadId":self.thread}}))
            .send()
            .await?
            .error_for_status()?
            .json()
            .await?;
        Ok((
            "ready",
            Some(draft["id"].as_str().ok_or(Error::Upstream)?.to_string()),
        ))
    }
}
