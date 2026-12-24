use crate::{
    Error, Result, Server, Service, now,
    secrets::{digest, random},
};
use axum::{
    Json,
    extract::{FromRequestParts, Path, Query, State},
    http::{HeaderMap, StatusCode, header, request::Parts},
    response::{IntoResponse, Redirect, Response},
};
use iridium_types::{Access, Account, Identity};
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};
use url::Url;

pub struct User {
    pub owner: String,
    pub session: String,
}
pub struct Mailbox(pub String);

impl User {
    pub async fn authenticate(s: &Service, token: &str) -> Result<Self> {
        let session = digest(token);
        let owner = sqlx::query_scalar("SELECT owner FROM sessions WHERE digest=? AND expires>?")
            .bind(&session)
            .bind(now())
            .fetch_optional(&s.db)
            .await?
            .ok_or(Error::Unauthorized)?;
        Ok(Self { owner, session })
    }
    pub async fn owns(&self, s: &Service, id: &str) -> Result<bool> {
        Ok(
            sqlx::query_scalar("SELECT EXISTS(SELECT 1 FROM accounts WHERE id=? AND owner=?)")
                .bind(id)
                .bind(&self.owner)
                .fetch_one(&s.db)
                .await?,
        )
    }
}
async fn user(s: &Service, headers: &HeaderMap) -> Result<User> {
    let token = headers
        .get(header::AUTHORIZATION)
        .and_then(|v| v.to_str().ok())
        .and_then(|v| v.strip_prefix("Bearer "))
        .ok_or(Error::Unauthorized)?;
    User::authenticate(s, token).await
}
impl FromRequestParts<Server> for User {
    type Rejection = Error;
    async fn from_request_parts(parts: &mut Parts, s: &Server) -> Result<Self> {
        user(s, &parts.headers).await
    }
}
impl FromRequestParts<Server> for Mailbox {
    type Rejection = Error;
    async fn from_request_parts(parts: &mut Parts, s: &Server) -> Result<Self> {
        let u = user(s, &parts.headers).await?;
        let Path(id) = Path::<String>::from_request_parts(parts, s)
            .await
            .map_err(|_| Error::Missing)?;
        if !u.owns(s, &id).await? {
            return Err(Error::Forbidden);
        }
        Ok(Self(id))
    }
}

const SCOPES: &[&str] = &[
    // Gmail modify also covers labels, drafts and listing send-as addresses.
    "gmail.modify",
    "calendar.events",
    "calendar.calendarlist.readonly",
    "chat.spaces.readonly",
    "chat.messages.readonly",
];

#[derive(Deserialize)]
pub struct Begin {
    #[serde(default)]
    native: bool,
    redirect: Option<String>,
}

pub async fn start(
    State(s): State<Server>,
    headers: HeaderMap,
    Json(begin): Json<Begin>,
) -> Result<Json<Value>> {
    let c = &s.config;
    if c.client.is_empty() || c.secret.is_empty() {
        return Err(Error::Disabled);
    }
    let owner = if headers.contains_key(header::AUTHORIZATION) {
        Some(user(&s, &headers).await?.owner)
    } else {
        None
    };
    let destination =
        if begin.native && begin.redirect.as_deref() == Some(iridium_types::APPLE_CALLBACK) {
            iridium_types::APPLE_CALLBACK.to_owned()
        } else if let Some(raw) = begin.redirect {
            let url = Url::parse(&raw).map_err(|_| Error::Bad("Invalid callback."))?;
            if url.scheme() != "http"
                || !matches!(url.host_str(), Some("127.0.0.1" | "[::1]" | "localhost"))
                || url.port().is_none()
                || !url.username().is_empty()
                || url.password().is_some()
                || url.fragment().is_some()
                || url.query().is_some()
            {
                return Err(Error::Bad("Use a loopback callback."));
            }
            url.to_string()
        } else if begin.native {
            String::new()
        } else {
            c.origin.clone()
        };
    let state = random();
    let proof = random();
    let verifier = random();
    let scopes = SCOPES
        .iter()
        .fold(String::from("openid email profile"), |mut scopes, item| {
            scopes.push_str(" https://www.googleapis.com/auth/");
            scopes.push_str(item);
            scopes
        });
    let mut url = Url::parse("https://accounts.google.com/o/oauth2/v2/auth").unwrap();
    url.query_pairs_mut().extend_pairs([
        ("client_id", c.client.as_str()),
        ("redirect_uri", &c.callback),
        ("scope", &scopes),
        ("response_type", "code"),
        ("state", &state),
        ("access_type", "offline"),
        ("prompt", "consent select_account"),
        ("code_challenge_method", "S256"),
        ("code_challenge", &digest(&verifier)),
    ]);
    sqlx::query("INSERT INTO challenges VALUES(?,?,?,?,?,?)")
        .bind(digest(&state))
        .bind(owner)
        .bind(destination)
        .bind(verifier)
        .bind(digest(&proof))
        .bind(now() + 600)
        .execute(&s.db)
        .await?;
    Ok(Json(json!({"url":url.as_str(),"proof":proof})))
}

#[derive(Deserialize)]
pub struct Callback {
    state: String,
    code: Option<String>,
}

#[derive(Serialize, Deserialize)]
struct Tokens {
    access_token: String,
    refresh_token: Option<String>,
    expires_in: i64,
}
#[derive(Serialize, Deserialize)]
struct Profile {
    sub: String,
    email: String,
    email_verified: bool,
    #[serde(default)]
    name: String,
    #[serde(default)]
    picture: String,
}

pub async fn callback(State(s): State<Server>, Query(q): Query<Callback>) -> Result<Response> {
    let (owner,dest,verifier,proof):(Option<String>,String,String,String)=sqlx::query_as(
        "DELETE FROM challenges WHERE digest=? AND expires>? RETURNING owner,destination,verifier,proof")
        .bind(digest(&q.state)).bind(now()).fetch_optional(&s.db).await?.ok_or(Error::Unauthorized)?;
    let Some(code) = q.code else {
        if dest.is_empty() {
            return Err(Error::Unauthorized);
        }
        return Ok(Redirect::to(&format!("{dest}?error=oauth_failed")).into_response());
    };
    let c = &s.config;
    let tokens: Tokens = s
        .http
        .post(&c.token_url)
        .form(&[
            ("grant_type", "authorization_code"),
            ("code", &code),
            ("client_id", &c.client),
            ("client_secret", &c.secret),
            ("redirect_uri", &c.callback),
            ("code_verifier", &verifier),
        ])
        .send()
        .await?
        .error_for_status()?
        .json()
        .await?;
    let profile: Profile = s
        .http
        .get(&c.profile_url)
        .bearer_auth(&tokens.access_token)
        .send()
        .await?
        .error_for_status()?
        .json()
        .await?;
    if !profile.email_verified || profile.sub.is_empty() || profile.email.is_empty() {
        return Err(Error::Forbidden);
    }
    // Defer linking until the initiating device also proves it received the callback.
    let grant = random();
    let data = serde_json::to_string(&(profile, tokens, now())).map_err(|_| Error::Internal)?;
    sqlx::query("INSERT INTO grants VALUES(?,?,?,?,?)")
        .bind(digest(&grant))
        .bind(owner)
        .bind(proof)
        .bind(s.vault.seal(&grant, &data)?)
        .bind(now() + 300)
        .execute(&s.db)
        .await?;
    if dest.is_empty() {
        return Ok(format!("Paste this code into Iridium on this device. The code expires in five minutes.\n\n{grant}").into_response());
    }
    Ok(Redirect::to(&format!("{dest}?code={grant}")).into_response())
}

#[derive(Deserialize)]
pub struct Exchange {
    code: String,
    proof: String,
}
pub async fn exchange(
    State(s): State<Server>,
    headers: HeaderMap,
    Json(q): Json<Exchange>,
) -> Result<Json<Value>> {
    let (link, payload): (Option<String>, Vec<u8>) = sqlx::query_as(
        "DELETE FROM grants WHERE digest=? AND proof=? AND expires>? RETURNING owner,payload",
    )
    .bind(digest(&q.code))
    .bind(digest(&q.proof))
    .bind(now())
    .fetch_optional(&s.db)
    .await?
    .ok_or(Error::Unauthorized)?;
    if let Some(owner) = &link
        && user(&s, &headers).await?.owner != *owner
    {
        return Err(Error::Forbidden);
    }
    let (p, t, issued): (Profile, Tokens, i64) =
        serde_json::from_str(&s.vault.open(&q.code, &payload)?).map_err(|_| Error::Internal)?;
    let mut tx = s.db.begin().await?;
    let previous: Option<(String, String, Vec<u8>)> =
        sqlx::query_as("SELECT owner,id,refresh FROM accounts WHERE google_id=?")
            .bind(&p.sub)
            .fetch_optional(&mut *tx)
            .await?;
    let (owner, id, old_refresh) = match previous {
        Some((owner, id, old)) => {
            if link.as_ref().is_some_and(|u| *u != owner) {
                return Err(Error::Conflict);
            }
            (owner, id, Some(old))
        }
        None => (link.unwrap_or_else(random), random(), None),
    };
    let refresh = match t.refresh_token.filter(|v| !v.is_empty()) {
        Some(v) => s.vault.seal(&format!("refresh/{id}"), &v)?,
        None => old_refresh.ok_or(Error::Upstream)?,
    };
    sqlx::query("INSERT INTO accounts(id,owner,email,google_id,name,picture,position,access,refresh,expires)
       VALUES(?,?,?,?,?,?,(SELECT coalesce(max(position),-1)+1 FROM accounts WHERE owner=?),?,?,?)
       ON CONFLICT(google_id) DO UPDATE SET name=excluded.name,picture=excluded.picture,email=excluded.email,
       access=excluded.access,refresh=excluded.refresh,expires=excluded.expires,watch_until=0")
       .bind(&id).bind(&owner).bind(p.email.to_lowercase()).bind(p.sub).bind(p.name).bind(p.picture).bind(&owner)
       .bind(s.vault.seal(&format!("access/{id}"),&t.access_token)?).bind(refresh).bind(issued+t.expires_in).execute(&mut *tx).await?;
    let token = random();
    sqlx::query("INSERT INTO sessions VALUES(?,?,?)")
        .bind(digest(&token))
        .bind(owner)
        .bind(now() + 30 * 86400)
        .execute(&mut *tx)
        .await?;
    tx.commit().await?;
    Ok(Json(json!({"session":token,"account":id})))
}

pub async fn identity(State(s): State<Server>, u: User) -> Result<Json<Identity>> {
    let accounts = sqlx::query_as::<_, Account>(
        "SELECT id,email,name,picture FROM accounts WHERE owner=? ORDER BY position,id",
    )
    .bind(&u.owner)
    .fetch_all(&s.db)
    .await?;
    Ok(Json(Identity {
        user: u.owner,
        accounts,
    }))
}
pub async fn logout(State(s): State<Server>, u: User) -> Result<StatusCode> {
    sqlx::query("DELETE FROM sessions WHERE digest=?")
        .bind(u.session)
        .execute(&s.db)
        .await?;
    Ok(StatusCode::NO_CONTENT)
}
pub async fn disconnect(State(s): State<Server>, Mailbox(id): Mailbox) -> Result<StatusCode> {
    sqlx::query("DELETE FROM accounts WHERE id=?")
        .bind(id)
        .execute(&s.db)
        .await?;
    Ok(StatusCode::NO_CONTENT)
}
pub async fn order(
    State(s): State<Server>,
    u: User,
    Json(mut ids): Json<Vec<String>>,
) -> Result<StatusCode> {
    let mut tx = s.db.begin().await?;
    let all: Vec<String> =
        sqlx::query_scalar("SELECT id FROM accounts WHERE owner=? ORDER BY position,id")
            .bind(u.owner)
            .fetch_all(&mut *tx)
            .await?;
    if ids.len() > all.len()
        || ids
            .iter()
            .enumerate()
            .any(|(i, id)| !all.contains(id) || ids[..i].contains(id))
    {
        return Err(Error::Bad("Invalid account order."));
    }
    for id in all {
        if !ids.contains(&id) {
            ids.push(id)
        }
    }
    for (i, id) in ids.iter().enumerate() {
        sqlx::query("UPDATE accounts SET position=? WHERE id=?")
            .bind(i as i64)
            .bind(id)
            .execute(&mut *tx)
            .await?;
    }
    tx.commit().await?;
    Ok(StatusCode::NO_CONTENT)
}

impl Service {
    pub async fn access(&self, id: &str) -> Result<Access> {
        let _lock = self.refresh[id.as_bytes()[0] as usize % self.refresh.len()]
            .lock()
            .await;
        let (access, refresh, mut expires): (Vec<u8>, Vec<u8>, i64) =
            sqlx::query_as("SELECT access,refresh,expires FROM accounts WHERE id=?")
                .bind(id)
                .fetch_one(&self.db)
                .await?;
        let context = format!("access/{id}");
        let token = if expires > now() + 90 {
            self.vault.open(&context, &access)?
        } else {
            let refresh_context = format!("refresh/{id}");
            let c = &self.config;
            let response = self
                .http
                .post(&c.token_url)
                .form(&[
                    ("grant_type", "refresh_token"),
                    ("client_id", &c.client),
                    ("client_secret", &c.secret),
                    (
                        "refresh_token",
                        &self.vault.open(&refresh_context, &refresh)?,
                    ),
                ])
                .send()
                .await?;
            if response.status() == StatusCode::BAD_REQUEST {
                let details: Value = response.json().await?;
                return if details["error"] == "invalid_grant" {
                    Err(Error::Reconnect)
                } else {
                    Err(Error::Upstream)
                };
            }
            let tokens: Tokens = response.error_for_status()?.json().await?;
            expires = now() + tokens.expires_in;
            let replacement = tokens
                .refresh_token
                .filter(|v| !v.is_empty())
                .map(|v| self.vault.seal(&refresh_context, &v))
                .transpose()?;
            let changed=sqlx::query("UPDATE accounts SET access=?,expires=?,refresh=coalesce(?,refresh) WHERE id=? AND refresh=?")
                .bind(self.vault.seal(&context,&tokens.access_token)?).bind(expires).bind(replacement).bind(id).bind(refresh)
                .execute(&self.db).await?.rows_affected();
            if changed == 0 {
                return Err(Error::Conflict);
            }
            tokens.access_token
        };
        Ok(Access { token, expires })
    }
}
pub async fn access(State(s): State<Server>, Mailbox(id): Mailbox) -> Result<Json<Access>> {
    let a = s.access(&id).await?;
    if !s.config.topic.is_empty() {
        let token = a.token.clone();
        tokio::spawn(async move {
            let _ = s.watch(&id, &token).await;
        });
    }
    Ok(Json(a))
}
