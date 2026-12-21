use crate::{
    Error, Result, Server,
    auth::Mailbox,
    now,
    secrets::{digest, random},
};
use axum::{
    Json,
    extract::{Path, State},
    http::{HeaderMap, StatusCode, header},
    response::Redirect,
};
use base64::{
    Engine,
    engine::general_purpose::{STANDARD, URL_SAFE_NO_PAD as B64},
};
use iridium_types::{Change, Snapshot, Tracking};
use serde_json::{Value, json};
use url::Url;

pub async fn snapshot(State(s): State<Server>, Mailbox(id): Mailbox) -> Result<Json<Snapshot>> {
    let mut tx = s.db.begin().await?;
    let preferences =
        sqlx::query_as("SELECT voice,facts,language,scheduling FROM accounts WHERE id=?")
            .bind(&id)
            .fetch_one(&mut *tx)
            .await?;
    let snippets = sqlx::query_as(
        "SELECT id,name,html,subject,shared FROM snippets WHERE account=? ORDER BY name",
    )
    .bind(&id)
    .fetch_all(&mut *tx)
    .await?;
    let jobs = sqlx::query_as(
        "SELECT id,kind,thread,due,state,mode,cancel_on_reply,draft,model,created,updated
         FROM jobs WHERE account=? AND state!='removed' ORDER BY due",
    )
    .bind(&id)
    .fetch_all(&mut *tx)
    .await?;
    let opens=sqlx::query_as("SELECT message,thread,recipient,device,agent,clicked,at FROM hits WHERE account=? ORDER BY at DESC,rowid DESC LIMIT 100")
        .bind(&id).fetch_all(&mut *tx).await?;
    tx.commit().await?;
    Ok(Json(Snapshot {
        preferences,
        snippets,
        jobs,
        opens,
    }))
}

#[derive(serde::Serialize, serde::Deserialize)]
pub(crate) struct Scheduled {
    pub raw: String,
    pub editor: String,
}

pub async fn scheduled(
    State(s): State<Server>,
    Mailbox(a): Mailbox,
    Json(id): Json<String>,
) -> Result<Json<Value>> {
    let encrypted:Vec<u8> = sqlx::query_scalar("SELECT raw FROM jobs WHERE account=? AND id=? AND kind='send' AND mode='editable' AND state IN ('pending','restored') AND raw IS NOT NULL")
        .bind(&a).bind(&id).fetch_one(&s.db).await?;
    let data = s.vault.open(&format!("send/{a}/{id}"), &encrypted)?;
    let envelope: Scheduled = serde_json::from_str(&data).map_err(|_| Error::Internal)?;
    Ok(Json(
        serde_json::from_str(&envelope.editor).map_err(|_| Error::Internal)?,
    ))
}

fn required(field: &str) -> Result<()> {
    if field.trim().is_empty() || field.len() > 512 {
        Err(Error::Bad("Invalid field."))
    } else {
        Ok(())
    }
}
fn schedule(id: &str, due: i64) -> Result<()> {
    required(id)?;
    if due <= 0 || id.starts_with("draft:") {
        return Err(Error::Bad("Invalid schedule."));
    }
    Ok(())
}

pub async fn change(
    State(s): State<Server>,
    Mailbox(a): Mailbox,
    Json(change): Json<Change>,
) -> Result<StatusCode> {
    let time = now();
    let mut event = "account.changed";
    match change {
        Change::Preferences(p) => {
            sqlx::query("UPDATE accounts SET voice=?,facts=?,language=?,scheduling=? WHERE id=?")
                .bind(p.voice)
                .bind(p.facts)
                .bind(p.language)
                .bind(p.scheduling)
                .bind(&a)
                .execute(&s.db)
                .await?;
        }
        Change::Snippet(v) => {
            required(&v.id)?;
            required(&v.name)?;
            if v.html.trim().is_empty() {
                return Err(Error::Bad("Enter snippet text."));
            }
            sqlx::query("INSERT INTO snippets VALUES(?,?,?,?,?,?) ON CONFLICT(account,id) DO UPDATE SET
                name=excluded.name,html=excluded.html,subject=excluded.subject,shared=excluded.shared")
                .bind(&a).bind(v.id).bind(v.name).bind(v.html).bind(v.subject).bind(v.shared).execute(&s.db).await?;
        }
        Change::DeleteSnippet { id } => {
            sqlx::query("DELETE FROM snippets WHERE account=? AND id=?")
                .bind(&a)
                .bind(id)
                .execute(&s.db)
                .await?;
        }
        Change::Remind {
            id,
            thread,
            created,
            due,
            mode,
            cancel_on_reply,
        } => {
            schedule(&id, due)?;
            required(&thread)?;
            sqlx::query(
                "INSERT INTO jobs(account,id,thread,kind,due,mode,cancel_on_reply,created,updated)
                VALUES(?,?,?,'reminder',?,?,?,?,?) ON CONFLICT(account,id) DO NOTHING",
            )
            .bind(&a)
            .bind(id)
            .bind(thread)
            .bind(due)
            .bind(mode)
            .bind(cancel_on_reply)
            .bind(if created > 0 { created.min(time) } else { time })
            .bind(time)
            .execute(&s.db)
            .await?;
        }
        Change::Schedule {
            id,
            thread,
            due,
            raw,
            editor,
            cancel_on_reply,
            created,
        } => {
            schedule(&id, due)?;
            let mode = if editor.is_some() { "editable" } else { "" };
            if (editor.is_some() && raw.is_none()) || (cancel_on_reply && editor.is_none()) {
                return Err(Error::Bad("Supply the message and editable draft."));
            }
            let payload = match raw {
                Some(mail) => {
                    if mail.is_empty() || B64.decode(&mail).is_err() {
                        return Err(Error::Bad("Use base64url mail."));
                    }
                    let data = if let Some(editor) = editor {
                        if !serde_json::from_str::<Value>(&editor).is_ok_and(|v| v.is_object()) {
                            return Err(Error::Bad("Invalid draft."));
                        }
                        serde_json::to_string(&Scheduled { raw: mail, editor })
                            .map_err(|_| Error::Internal)?
                    } else {
                        mail
                    };
                    Some(s.vault.seal(&format!("send/{a}/{id}"), &data)?)
                }
                None => None,
            };
            sqlx::query("INSERT INTO jobs(account,id,thread,kind,due,raw,created,updated,mode,cancel_on_reply) VALUES(?,?,?,'send',?,?,?,?,?,?)
                ON CONFLICT(account,id) DO NOTHING")
                .bind(&a).bind(id).bind(&thread).bind(due).bind(payload).bind(if created>0 {created.min(time)} else {time}).bind(time).bind(mode).bind(cancel_on_reply && !thread.is_empty()).execute(&s.db).await?;
            event = "outbox.changed";
        }
        Change::Reschedule {
            id,
            due,
            cancel_on_reply,
        } => {
            schedule(&id, due)?;
            let updated = sqlx::query("UPDATE jobs SET due=?,cancel_on_reply=(? AND thread!=''),updated=? WHERE account=? AND id=? AND kind='send' AND mode='editable' AND state='pending'")
                .bind(due).bind(cancel_on_reply).bind(time).bind(&a).bind(id).execute(&s.db).await?;
            if updated.rows_affected() != 1 {
                return Err(Error::Conflict);
            }
            event = "outbox.changed";
        }
        Change::RestoreScheduled { id } => {
            let updated = sqlx::query("UPDATE jobs SET state='restored', updated=? WHERE account=? AND id=? AND kind='send' AND mode='editable' AND state IN ('pending','restored')")
                .bind(time).bind(&a).bind(id).execute(&s.db).await?;
            if updated.rows_affected() != 1 {
                return Err(Error::Conflict);
            }
            event = "outbox.changed";
        }
        Change::ForgetRestored { id } => {
            sqlx::query("UPDATE jobs SET state='removed',raw=NULL,updated=? WHERE account=? AND id=? AND kind='send' AND state='restored'")
                .bind(time).bind(&a).bind(id).execute(&s.db).await?;
            event = "outbox.changed";
        }
        Change::Cancel { id } => {
            // Keep the id so a delayed retry from another device cannot recreate a cancelled send.
            let kind: Option<String> = sqlx::query_scalar(
                "UPDATE jobs SET state='removed',raw=NULL,draft='',updated=?
                 WHERE account=? AND id=? AND state!='running' AND NOT (kind='send' AND mode='editable' AND state IN ('pending','restored')) RETURNING kind",
            )
            .bind(time)
            .bind(&a)
            .bind(id)
            .fetch_optional(&s.db)
            .await?;
            if kind.is_none() {
                return Err(Error::Missing);
            }
            if kind.as_deref() == Some("send") {
                event = "outbox.changed"
            }
        }
        Change::AutoDraft { thread, mode } => {
            required(&thread)?;
            required(&mode)?;
            let count=sqlx::query("INSERT INTO jobs(account,id,thread,kind,due,mode,model,created,updated)
               VALUES(?,?,?,'draft',?,?,'template',?,?) ON CONFLICT(account,id) DO UPDATE SET
               state='pending',mode=excluded.mode,due=excluded.due,updated=excluded.updated WHERE state NOT IN ('user_owned','running')")
               .bind(&a).bind(format!("draft:{thread}")).bind(thread).bind(time).bind(mode).bind(time).bind(time).execute(&s.db).await?.rows_affected();
            if count == 0 {
                return Err(Error::Conflict);
            }
        }
        Change::ClaimDraft { thread } => {
            let count=sqlx::query("UPDATE jobs SET state='user_owned',updated=? WHERE account=? AND kind='draft' AND thread=? AND state='ready'")
                .bind(time).bind(&a).bind(thread).execute(&s.db).await?.rows_affected();
            if count == 0 {
                return Err(Error::Conflict);
            }
        }
    }
    s.notify(&a, event, "");
    Ok(StatusCode::NO_CONTENT)
}

pub async fn issue(
    State(s): State<Server>,
    Mailbox(a): Mailbox,
    Json(t): Json<Tracking>,
) -> Result<Json<Value>> {
    required(&t.message)?;
    let target = if let Some(raw) = t.target {
        let url = Url::parse(&raw).map_err(|_| Error::Bad("Invalid link."))?;
        if !matches!(url.scheme(), "http" | "https")
            || !url.has_host()
            || !url.username().is_empty()
            || url.password().is_some()
        {
            return Err(Error::Bad("Invalid link."));
        }
        Some(url.to_string())
    } else {
        None
    };
    let route = if target.is_some() { "click" } else { "open" };
    let token = random();
    let expires = now() + 90 * 86400;
    sqlx::query("INSERT INTO links VALUES(?,?,?,?,?,?,?)")
        .bind(digest(&token))
        .bind(a)
        .bind(t.message)
        .bind(t.thread)
        .bind(t.recipient)
        .bind(target)
        .bind(expires)
        .execute(&s.db)
        .await?;
    Ok(Json(
        json!({"path":format!("/{route}/{token}"),"expires":expires}),
    ))
}

async fn record(s: &Server, token: String, h: HeaderMap, clicked: bool) -> Result<Option<String>> {
    let agent = h
        .get(header::USER_AGENT)
        .and_then(|v| v.to_str().ok())
        .unwrap_or_default();
    let ua = agent.to_lowercase();
    let device = if ["mobile", "android", "iphone"]
        .iter()
        .any(|x| ua.contains(x))
    {
        "phone"
    } else {
        "desktop"
    };
    let mut tx = s.db.begin().await?;
    let key = digest(&token);
    let Some((a,thread,target)):Option<(String,String,Option<String>)>=sqlx::query_as(
        "SELECT account,thread,target FROM links WHERE digest=? AND expires>? AND (target IS NOT NULL)=?")
        .bind(&key).bind(now()).bind(clicked).fetch_optional(&mut *tx).await? else{return Ok(None)};
    sqlx::query("INSERT INTO hits SELECT account,message,thread,recipient,?,?,?,? FROM links WHERE digest=?")
        .bind(device).bind(agent).bind(clicked).bind(now()).bind(key).execute(&mut *tx).await?;
    tx.commit().await?;
    s.notify(&a, "open.recorded", &thread);
    Ok(target)
}
pub async fn pixel(
    State(s): State<Server>,
    Path(token): Path<String>,
    headers: HeaderMap,
) -> impl axum::response::IntoResponse {
    let _ = record(&s, token, headers, false).await;
    (
        [(header::CONTENT_TYPE, "image/gif")],
        STANDARD
            .decode("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7")
            .unwrap(),
    )
}
pub async fn click(
    State(s): State<Server>,
    Path(token): Path<String>,
    headers: HeaderMap,
) -> Result<Redirect> {
    let target = record(&s, token, headers, true)
        .await?
        .ok_or(Error::Missing)?;
    Ok(Redirect::to(&target))
}
