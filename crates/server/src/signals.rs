use crate::{Error, Result, Server, Service, auth::User, now};
use axum::{
    Json,
    extract::{
        Query, State,
        ws::{Message, WebSocket, WebSocketUpgrade},
    },
    http::{HeaderMap, StatusCode, header},
    response::Response,
};
use base64::{Engine, engine::general_purpose::STANDARD};
use iridium_types::Signal;
use serde::Deserialize;
use serde_json::{Value, json};
use subtle::ConstantTimeEq;
use tokio::time::{Duration, interval, timeout};

impl Service {
    pub async fn watch(&self, id: &str, token: &str) -> Result<()> {
        let now = now();
        let count = sqlx::query("UPDATE accounts SET watch_until=? WHERE id=? AND watch_until<=?")
            .bind(now + 300)
            .bind(id)
            .bind(now)
            .execute(&self.db)
            .await?
            .rows_affected();
        if count == 0 {
            return Ok(());
        }
        let response: Value = self
            .http
            .post(format!("{}/watch", self.config.gmail))
            .bearer_auth(token)
            .json(&json!({"topicName":self.config.topic}))
            .send()
            .await?
            .error_for_status()?
            .json()
            .await?;
        let expires = response["expiration"]
            .as_str()
            .and_then(|v| v.parse::<i64>().ok())
            .ok_or(Error::Upstream)?
            / 1000;
        sqlx::query("UPDATE accounts SET watch_until=? WHERE id=?")
            .bind(expires - 86400)
            .bind(id)
            .execute(&self.db)
            .await?;
        Ok(())
    }
}
#[derive(Deserialize)]
pub struct PushQuery {
    token: Option<String>,
}
#[derive(Deserialize)]
pub struct Envelope {
    message: Data,
}
#[derive(Deserialize)]
struct Data {
    data: String,
}
#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct History {
    email_address: String,
    history_id: Value,
}

pub async fn push(
    State(s): State<Server>,
    Query(q): Query<PushQuery>,
    Json(e): Json<Envelope>,
) -> Result<StatusCode> {
    let secret = &s.config.push_secret;
    if secret.is_empty()
        || !bool::from(
            secret
                .as_bytes()
                .ct_eq(q.token.unwrap_or_default().as_bytes()),
        )
    {
        return Err(Error::Forbidden);
    }
    let data = STANDARD
        .decode(e.message.data)
        .map_err(|_| Error::Bad("Invalid push data."))?;
    let h: History =
        serde_json::from_slice(&data).map_err(|_| Error::Bad("Invalid notification."))?;
    let history = match h.history_id {
        Value::String(v) if v.parse::<u64>().is_ok() => v,
        Value::Number(n) if n.is_u64() => n.to_string(),
        _ => return Err(Error::Bad("Invalid history id.")),
    };
    if let Some(account) = sqlx::query_scalar("SELECT id FROM accounts WHERE email=?")
        .bind(h.email_address.to_lowercase())
        .fetch_optional(&s.db)
        .await?
    {
        let _ = s.events.send(Signal {
            account,
            event: "mail.history".into(),
            thread: String::new(),
            history: Some(history),
        });
    }
    Ok(StatusCode::NO_CONTENT)
}

#[derive(Deserialize)]
pub struct Filter {
    account: Option<String>,
}
pub async fn subscribe(
    State(s): State<Server>,
    Query(filter): Query<Filter>,
    headers: HeaderMap,
    ws: WebSocketUpgrade,
) -> Result<Response> {
    if let Some(origin) = headers.get(header::ORIGIN)
        && !s.config.allowed.contains(origin)
    {
        return Err(Error::Forbidden);
    }
    Ok(ws
        .max_message_size(2048)
        .on_upgrade(move |socket| async move {
            let _ = feed(s, filter, socket).await;
        }))
}

// Authenticate in the first frame so access logs never contain session credentials.
async fn feed(s: Server, filter: Filter, mut socket: WebSocket) -> Result<()> {
    let Ok(Some(Ok(Message::Text(token)))) = timeout(Duration::from_secs(5), socket.recv()).await
    else {
        return Err(Error::Unauthorized);
    };
    let user = User::authenticate(&s, &token).await?;
    if let Some(id) = &filter.account
        && !user.owns(&s, id).await?
    {
        return Err(Error::Forbidden);
    }
    let mut events = s.events.subscribe();
    let mut ping = interval(Duration::from_secs(25));
    socket
        .send(Message::Text("ready".into()))
        .await
        .map_err(|_| Error::Internal)?;
    loop {
        let msg = tokio::select! {
            msg=socket.recv()=>match msg{None|Some(Err(_))|Some(Ok(Message::Close(_)))=>break,_=>continue},
            _=ping.tick()=>{
                User::authenticate(&s,&token).await?;
                Message::Ping(Default::default())
            }
            event=events.recv()=>{
                let Ok(event)=event else{break};
                if filter.account.as_ref().is_some_and(|a|a!=&event.account){continue}
                User::authenticate(&s,&token).await?;
                if !user.owns(&s,&event.account).await?{continue}
                Message::Text(serde_json::to_string(&event).map_err(|_|Error::Internal)?.into())
            }
        };
        if !matches!(
            timeout(Duration::from_secs(3), socket.send(msg)).await,
            Ok(Ok(()))
        ) {
            break;
        }
    }
    Ok(())
}
