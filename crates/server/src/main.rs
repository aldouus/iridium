#![forbid(unsafe_code)]

mod auth;
mod features;
mod images;
mod secrets;
mod signals;
#[cfg(test)]
mod tests;
mod worker;

use axum::{
    Json, Router,
    extract::{DefaultBodyLimit, State},
    http::{HeaderValue, Method, StatusCode, header},
    response::{IntoResponse, Response},
    routing::{get, post, put},
};
use iridium_types::Signal;
use serde_json::json;
use sqlx::{
    SqlitePool,
    sqlite::{SqliteConnectOptions, SqliteJournalMode, SqlitePoolOptions},
};
use std::{
    env,
    sync::Arc,
    time::{Duration, SystemTime, UNIX_EPOCH},
};
use tokio::sync::{Mutex, broadcast};
use tower_http::{
    cors::CorsLayer,
    services::ServeDir,
    set_header::{SetResponseHeader, SetResponseHeaderLayer},
};

type Result<T> = std::result::Result<T, Error>;
type Server = Arc<Service>;

#[derive(Debug)]
enum Error {
    Bad(&'static str),
    Unauthorized,
    Reconnect,
    Forbidden,
    Missing,
    Conflict,
    Upstream,
    Internal,
    Disabled,
}
impl From<sqlx::Error> for Error {
    fn from(e: sqlx::Error) -> Self {
        match e {
            sqlx::Error::RowNotFound => Self::Missing,
            sqlx::Error::Database(e) if e.is_unique_violation() => Self::Conflict,
            _ => {
                eprintln!("The database query failed. {e}");
                Self::Internal
            }
        }
    }
}
impl From<reqwest::Error> for Error {
    fn from(_: reqwest::Error) -> Self {
        Self::Upstream
    }
}
impl IntoResponse for Error {
    fn into_response(self) -> Response {
        use StatusCode as S;
        let (status, message) = match self {
            Self::Bad(m) => (S::BAD_REQUEST, m),
            Self::Unauthorized => (S::UNAUTHORIZED, "Sign in again."),
            Self::Reconnect => (S::PRECONDITION_REQUIRED, "Reconnect the Google account."),
            Self::Forbidden => (S::FORBIDDEN, "Access denied."),
            Self::Missing => (S::NOT_FOUND, "The item does not exist."),
            Self::Conflict => (
                S::CONFLICT,
                "The item conflicts with an existing account or job.",
            ),
            Self::Upstream => (S::BAD_GATEWAY, "The Google request failed."),
            Self::Internal => (
                S::INTERNAL_SERVER_ERROR,
                "The service could not complete the operation.",
            ),
            Self::Disabled => (S::SERVICE_UNAVAILABLE, "Configure Google OAuth first."),
        };
        (status, Json(json!({"error":message}))).into_response()
    }
}

fn now() -> i64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap_or_default()
        .as_secs() as i64
}

struct Config {
    origin: String,
    callback: String,
    client: String,
    secret: String,
    token_url: String,
    profile_url: String,
    gmail: String,
    topic: String,
    push_secret: String,
    allowed: Vec<HeaderValue>,
}
impl Config {
    fn load() -> Self {
        let var = |key: &str| env::var(key).unwrap_or_default();
        let mut client = var("GOOGLE_CLIENT_ID");
        let mut secret = var("GOOGLE_CLIENT_SECRET");
        if (client.is_empty() || secret.is_empty()) && std::path::Path::new(".env").exists() {
            let entries =
                dotenvy::from_path_iter(".env").unwrap_or_else(|_| panic!("Cannot read .env"));
            for entry in entries {
                let (name, value) = entry.unwrap_or_else(|_| panic!("Invalid entry in .env"));
                match name.as_str() {
                    "GOOGLE_CLIENT_ID" if client.is_empty() => client = value,
                    "GOOGLE_CLIENT_SECRET" if secret.is_empty() => secret = value,
                    _ => {}
                }
            }
        }
        let origin = env::var("MAIL_APP_ORIGIN")
            .unwrap_or_else(|_| "http://localhost:8081".into())
            .trim_end_matches('/')
            .to_string();
        let allowed = std::iter::once(origin.as_str())
            .chain(var("MAIL_ALLOWED_ORIGINS").split(','))
            .map(str::trim)
            .filter(|s| !s.is_empty())
            .map(|s| s.parse().expect("Invalid origin."))
            .collect();
        Self {
            callback: env::var("MAIL_OAUTH_REDIRECT")
                .unwrap_or_else(|_| format!("{origin}/v1/auth/google/callback")),
            origin,
            client,
            secret,
            token_url: "https://oauth2.googleapis.com/token".into(),
            profile_url: "https://openidconnect.googleapis.com/v1/userinfo".into(),
            gmail: "https://gmail.googleapis.com/gmail/v1/users/me".into(),
            topic: var("MAIL_PUBSUB_TOPIC"),
            push_secret: var("MAIL_PUBSUB_TOKEN"),
            allowed,
        }
    }
}

struct Service {
    db: SqlitePool,
    config: Config,
    vault: secrets::Vault,
    http: reqwest::Client,
    events: broadcast::Sender<Signal>,
    refresh: [Mutex<()>; 32],
}

impl Service {
    async fn start(config: Config, path: &str, key: &str) -> Result<Server> {
        let vault = secrets::Vault::new(key)?;
        let options = SqliteConnectOptions::new()
            .filename(path)
            .create_if_missing(true)
            .foreign_keys(true)
            .journal_mode(SqliteJournalMode::Wal);
        let mut pool = SqlitePoolOptions::new().max_connections(1);
        if path == ":memory:" {
            // Closing the only connection destroys the in-memory database.
            pool = pool
                .max_lifetime(None)
                .idle_timeout(None)
                .test_before_acquire(false);
        }
        let db = pool.connect_with(options).await?;
        sqlx::raw_sql(include_str!("schema.sql"))
            .execute(&db)
            .await?;
        // Validate the key before recovering work or accepting new credentials.
        sqlx::query("INSERT OR IGNORE INTO vault VALUES(1,?)")
            .bind(vault.seal("database", "iridium")?)
            .execute(&db)
            .await?;
        let probe: Vec<u8> = sqlx::query_scalar("SELECT probe FROM vault WHERE id=1")
            .fetch_one(&db)
            .await?;
        if vault.open("database", &probe).as_deref().ok() != Some("iridium") {
            return Err(Error::Bad("The data key cannot open this database."));
        }
        // A crash after Gmail accepted a send is ambiguous. Never resend it automatically.
        sqlx::query(
            "UPDATE jobs SET state=CASE kind WHEN 'reminder' THEN 'pending' ELSE 'uncertain' END,
                     raw=NULL WHERE state='running'",
        )
        .execute(&db)
        .await?;
        Ok(Arc::new(Self {
            db,
            config,
            vault,
            http: reqwest::Client::builder()
                .timeout(Duration::from_secs(20))
                .redirect(reqwest::redirect::Policy::none())
                .build()?,
            events: broadcast::channel(256).0,
            refresh: std::array::from_fn(|_| Mutex::new(())),
        }))
    }
    fn notify(&self, account: &str, event: &str, thread: &str) {
        let _ = self.events.send(Signal {
            account: account.into(),
            event: event.into(),
            thread: thread.into(),
            history: None,
        });
    }
}

fn web(root: impl AsRef<std::path::Path>) -> Router {
    Router::new()
        .fallback_service(SetResponseHeader::appending(
            ServeDir::new(root).precompressed_gzip(),
            header::VARY,
            HeaderValue::from_static("accept-encoding"),
        ))
        .layer(axum::middleware::map_request(
            |mut request: axum::extract::Request| async move {
                // Only mail routes use the app shell. Missing assets and API paths stay 404s.
                if iridium_types::MailRoute::parse(request.uri().path()).is_some() {
                    *request.uri_mut() = axum::http::Uri::from_static("/index.html");
                }
                request
            },
        ))
        .layer(SetResponseHeaderLayer::overriding(
            header::REFERRER_POLICY,
            HeaderValue::from_static("no-referrer"),
        ))
}

fn routes(s: Server) -> Router {
    let callback = url::Url::parse(&s.config.callback).expect("Invalid MAIL_OAUTH_REDIRECT");
    let cors = CorsLayer::new()
        .allow_origin(s.config.allowed.clone())
        .allow_methods([Method::GET, Method::POST, Method::PUT, Method::DELETE])
        .allow_headers([header::AUTHORIZATION, header::CONTENT_TYPE]);
    Router::new()
        .route(
            "/healthz",
            get(|State(s): State<Server>| async move {
                sqlx::query("SELECT 1").execute(&s.db).await?;
                Ok::<_, Error>("ok")
            }),
        )
        .route("/auth/start", post(auth::start))
        .route(callback.path(), get(auth::callback))
        .route("/auth/exchange", post(auth::exchange))
        .route("/session", get(auth::identity).delete(auth::logout))
        .route("/accounts/order", put(auth::order))
        .route(
            "/accounts/{id}",
            get(features::snapshot)
                .post(features::change)
                .delete(auth::disconnect),
        )
        .route("/accounts/{id}/access", post(auth::access))
        .route("/accounts/{id}/links", post(features::issue))
        .route("/accounts/{id}/scheduled", post(features::scheduled))
        .route(
            "/images",
            post(images::load).layer(DefaultBodyLimit::max(16384)),
        )
        .route("/open/{token}", get(features::pixel))
        .route("/click/{token}", get(features::click).post(features::click))
        .route("/push", post(signals::push))
        .route("/events", get(signals::subscribe))
        .layer(DefaultBodyLimit::max(72 * 1024 * 1024))
        .layer(SetResponseHeaderLayer::overriding(
            header::CACHE_CONTROL,
            HeaderValue::from_static("no-store"),
        ))
        .layer(SetResponseHeaderLayer::overriding(
            header::REFERRER_POLICY,
            HeaderValue::from_static("no-referrer"),
        ))
        .fallback_service(web(env::var("MAIL_WEB").unwrap_or_else(|_| "dist".into())))
        .layer(cors)
        .with_state(s)
}

#[tokio::main]
async fn main() -> std::io::Result<()> {
    let db = env::var("MAIL_DB").unwrap_or_else(|_| "iridium.db".into());
    let addr = env::var("MAIL_ADDR").unwrap_or_else(|_| "127.0.0.1:8081".into());
    let listener = tokio::net::TcpListener::bind(addr).await?;
    let s = Service::start(Config::load(), &db, &secrets::key(&db)?)
        .await
        .expect("The service could not start.");
    eprintln!("Iridium listens on {}.", listener.local_addr()?);
    let (stop, rx) = tokio::sync::watch::channel(false);
    let worker = tokio::spawn(worker::run(s.clone(), rx));
    axum::serve(listener, routes(s))
        .with_graceful_shutdown(async move {
            #[cfg(unix)]
            {
                use tokio::signal::unix::{SignalKind, signal};
                let mut term = signal(SignalKind::terminate()).expect("SIGTERM");
                tokio::select! { _=term.recv()=>(), _=tokio::signal::ctrl_c()=>() }
            }
            #[cfg(not(unix))]
            let _ = tokio::signal::ctrl_c().await;
            let _ = stop.send(true);
        })
        .await?;
    let _ = worker.await;
    Ok(())
}
