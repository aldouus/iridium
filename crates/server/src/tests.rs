use super::*;
use axum::{
    body::{Body, to_bytes},
    http::Request,
};
use base64::{Engine, engine::general_purpose::STANDARD};
use secrets::{digest, random};
use serde_json::Value;
use std::sync::atomic::{AtomicUsize, Ordering};
use tower::ServiceExt;

async fn serve(app: Router) -> String {
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let addr = listener.local_addr().unwrap();
    tokio::spawn(async move { axum::serve(listener, app).await.unwrap() });
    format!("http://{addr}")
}

async fn fixture() -> (Server, Arc<AtomicUsize>) {
    let sends = Arc::new(AtomicUsize::new(0));
    let count = sends.clone();
    use axum::Form;
    use std::collections::HashMap;
    let google = Router::new()
        .route("/token",post(|Form(fields):Form<HashMap<String,String>>| async move {
            if fields.get("refresh_token").is_some_and(|value|value=="revoked") {
                return (StatusCode::BAD_REQUEST,Json(json!({"error":"invalid_grant"})));
            }
            (StatusCode::OK,Json(json!({
                "access_token":"access-secret","refresh_token":"refresh-secret","expires_in":3600
            })))
        }))
        .route("/profile", get(||async{
            Json(json!({"sub":"google1","email":"One@Example.org","email_verified":true,
                "picture":"https://lh3.googleusercontent.com/a/example"}))
        }))
        .route("/watch",post(|| async {
            Json(json!({"expiration":((now()+86400*5)*1000).to_string()}))
        }))
        .route("/messages/send",post(move|Json(body):Json<Value>|async move {
            count.fetch_add(1,Ordering::SeqCst);
            match body["raw"].as_str() {
                Some("YWJj") => Ok(Json(json!({"id":"sent"}))),
                Some("ZmFpbA") => Err(StatusCode::BAD_REQUEST),
                Some("dGltZW91dA") => Err(StatusCode::GATEWAY_TIMEOUT),
                _ => panic!("Unexpected mail.")
            }
        }))
        .route("/messages",post(|Json(body):Json<Value>| async move {
            assert_eq!(body["threadId"],"t");
            assert_eq!(body["labelIds"],json!(["INBOX"]));
            let raw = base64::engine::general_purpose::URL_SAFE_NO_PAD.decode(body["raw"].as_str().unwrap()).unwrap();
            let raw = String::from_utf8(raw).unwrap();
            assert!(raw.contains("reminder@iridium.invalid"));
            assert!(raw.contains("To: <a@test.org>"));
            assert!(raw.contains("In-Reply-To: <original@example.org>"));
            assert!(raw.contains("References: <original@example.org>"));
            assert!(raw.contains("Subject: Project update"));
            Json(json!({"threadId":"t","id":"private-reminder"}))
        }))
        .route("/threads/t",get(||async{
            Json(json!({"messages":[{
                "internalDate":((now()+1)*1000).to_string(),
                "payload":{"headers":[{"name":"From","value":"user@example.org"},{"name":"Subject","value":"Project update"},{"name":"Message-ID","value":"<original@example.org>"}]}
            }]}))
        }))
        .route("/drafts",post(|Json(body):Json<Value>|async move {
            assert_eq!(body["message"]["threadId"],"t");
            Json(json!({"id":"gmail-draft"}))
        }));
    let gmail = serve(google).await;
    let cfg = Config {
        token_url: format!("{gmail}/token"),
        profile_url: format!("{gmail}/profile"),
        gmail,
        client: "id".into(),
        secret: "secret".into(),
        push_secret: "push".into(),
        topic: "test".into(),
        ..Config::load()
    };
    let s = Service::start(cfg, ":memory:", &random()).await.unwrap();
    for (id, owner) in [("a", "u"), ("b", "u"), ("c", "v")] {
        sqlx::query(
            "INSERT INTO accounts(id,owner,email,google_id,name,picture,position,access,refresh,expires)
             VALUES(?,?,?,?,'','',0,?,?,0)"
        )
        .bind(id).bind(owner).bind(format!("{id}@test.org")).bind(id)
        .bind(s.vault.seal(&format!("access/{id}"),"expired").unwrap())
        .bind(s.vault.seal(&format!("refresh/{id}"),"refresh").unwrap())
        .execute(&s.db).await.unwrap();
    }
    for owner in ["u", "v"] {
        sqlx::query("INSERT INTO sessions VALUES(?,?,?)")
            .bind(digest(owner))
            .bind(owner)
            .bind(now() + 600)
            .execute(&s.db)
            .await
            .unwrap();
    }
    (s, sends)
}
#[tokio::test]
async fn direct_mail_links_use_the_web_shell_and_preserve_asset_errors() {
    let app = web(concat!(env!("CARGO_MANIFEST_DIR"), "/../../web"));
    for path in [
        "/sam@example.org",
        "/sam@example.org/thread/abc123",
        "/sam@example.org/search/from%3Afoo%40example.org%20%2F%20bar",
        "/sam@example.org/search/luma/thread/abc123",
    ] {
        let request = Request::builder().uri(path).body(Body::empty()).unwrap();
        let response = app.clone().oneshot(request).await.unwrap();
        assert_eq!(response.status(), StatusCode::OK, "{path}");
        assert_eq!(response.headers()[header::REFERRER_POLICY], "no-referrer");
        assert_eq!(
            to_bytes(response.into_body(), 1 << 20)
                .await
                .unwrap()
                .as_ref(),
            include_bytes!("../../../web/index.html")
        );
    }
    for path in [
        "/x.js",
        "/not-an-account/thread/abc",
        "/sam@example.org/search",
        "/accounts/missing/bad",
    ] {
        let request = Request::builder().uri(path).body(Body::empty()).unwrap();
        assert_eq!(
            app.clone().oneshot(request).await.unwrap().status(),
            StatusCode::NOT_FOUND
        );
    }
}

async fn request(
    s: &Server,
    method: &str,
    path: &str,
    session: &str,
    data: Value,
    status: u16,
) -> (axum::http::HeaderMap, Value) {
    let mut req = Request::builder()
        .uri(path)
        .method(method)
        .header(header::CONTENT_TYPE, "application/json");
    if !session.is_empty() {
        req = req.header(header::AUTHORIZATION, format!("Bearer {session}"))
    }
    let res = routes(s.clone())
        .oneshot(req.body(Body::from(data.to_string())).unwrap())
        .await
        .unwrap();
    let (parts, body) = res.into_parts();
    let bytes = to_bytes(body, 1 << 20).await.unwrap();
    assert_eq!(
        parts.status,
        status,
        "{path}: {}",
        String::from_utf8_lossy(&bytes)
    );
    (
        parts.headers,
        serde_json::from_slice(&bytes).unwrap_or(Value::Null),
    )
}
#[tokio::test]
async fn image_route_requires_session_and_rejects_unsafe_urls() {
    let (s, _) = fixture().await;
    request(
        &s,
        "POST",
        "/images",
        "",
        json!({"url":"https://example.org/a"}),
        401,
    )
    .await;
    for url in [
        "http://example.org/image.png",
        "https://localhost/a",
        "https://127.0.0.1/a",
        "https://[::1]/",
        "https://user:pass@example.org/a",
        "https://example.org:8081/a",
    ] {
        request(&s, "POST", "/images", "u", json!({"url":url}), 400).await;
    }
}

#[tokio::test]
#[ignore = "Requires access to an external HTTPS image"]
async fn public_image_through_authenticated_route() {
    let (s, _) = fixture().await;
    let app = serve(routes(s)).await;
    let response = reqwest::Client::new().post(format!("{app}/images"))
        .bearer_auth("u")
        .json(&json!({"url":"https://www.google.com/images/branding/googlelogo/2x/googlelogo_color_272x92dp.png"}))
        .send().await.unwrap();
    assert_eq!(response.status(), 200);
    assert_eq!(response.headers()[header::CACHE_CONTROL], "no-store");
    assert_eq!(response.headers()[header::CONTENT_TYPE], "image/png");
    assert!(response.bytes().await.unwrap().starts_with(b"\x89PNG"));
}

#[tokio::test]
#[ignore = "Requires access to Google's favicon service"]
async fn public_favicon_redirects_use_the_image_proxy() {
    let (s, _) = fixture().await;
    let app = serve(routes(s)).await;
    let client = reqwest::Client::new();
    for domain in ["github.com", "no-such-favicon.invalid"] {
        let url = format!("https://www.google.com/s2/favicons?domain={domain}&sz=64");
        let response = client
            .post(format!("{app}/images"))
            .bearer_auth("u")
            .json(&json!({"url": url}))
            .send()
            .await
            .unwrap();
        if domain.ends_with(".invalid") {
            assert_eq!(response.status(), StatusCode::BAD_GATEWAY);
        } else {
            assert_eq!(response.status(), StatusCode::OK);
            assert!(
                response.headers()[header::CONTENT_TYPE]
                    .to_str()
                    .unwrap()
                    .starts_with("image/")
            );
            assert!((1..=64 * 1024).contains(&response.bytes().await.unwrap().len()));
        }
    }
}

async fn change(s: &Server, data: Value, status: u16) {
    request(s, "POST", "/accounts/a", "u", data, status).await;
}
async fn snapshot(s: &Server) -> Value {
    request(s, "GET", "/accounts/a", "u", Value::Null, 200)
        .await
        .1
}

#[tokio::test]
async fn in_memory_databases_keep_the_only_connection() {
    let (s, _) = fixture().await;
    assert_eq!(s.db.options().get_max_lifetime(), None);
    assert_eq!(s.db.options().get_idle_timeout(), None);
    assert_eq!(s.db.options().get_max_connections(), 1);
    assert!(!s.db.options().get_test_before_acquire());
}

#[tokio::test]
async fn web_and_native_sign_in_share_an_identity_but_prevent_foreign_linking() {
    let (s, _) = fixture().await;
    let server = serve(routes(s.clone())).await;
    let client = reqwest::Client::builder()
        .redirect(reqwest::redirect::Policy::none())
        .build()
        .unwrap();
    let mut account = None;
    for (native, redirect, user, status) in [
        (true, None, "", 200),
        (true, Some(iridium_types::APPLE_CALLBACK), "", 200),
        (false, None, "", 200),
        (false, None, "v", 409),
    ] {
        let (_, start) = request(
            &s,
            "POST",
            "/auth/start",
            user,
            json!({"native":native,"redirect":redirect}),
            200,
        )
        .await;
        let url = url::Url::parse(start["url"].as_str().unwrap()).unwrap();
        let state = url.query_pairs().find(|(k, _)| k == "state").unwrap().1;
        let callback = client
            .get(format!(
                "{server}/v1/auth/google/callback?state={state}&code=example"
            ))
            .send()
            .await
            .unwrap();
        let grant = if native && redirect.is_none() {
            assert_eq!(callback.status(), 200);
            let page = callback.text().await.unwrap();
            assert!(!page.contains("secret"));
            page.split_whitespace().last().unwrap().to_owned()
        } else {
            assert_eq!(callback.status(), 303);
            let location = callback.headers()["location"].to_str().unwrap();
            let (origin, code) = location.split_once("?code=").unwrap();
            assert_eq!(origin, redirect.unwrap_or(&s.config.origin));
            code.to_owned()
        };
        let body = json!({"code":grant,"proof":start["proof"]});
        let (_, login) = request(&s, "POST", "/auth/exchange", user, body, status).await;
        if status == 200 {
            let id = login["account"].as_str().unwrap();
            assert_eq!(account.get_or_insert_with(|| id.to_owned()), id);
            let session = login["session"].as_str().unwrap();
            let (_, identity) = request(&s, "GET", "/session", session, Value::Null, 200).await;
            assert_eq!(identity["accounts"].as_array().unwrap().len(), 1);
            assert_eq!(identity["accounts"][0]["id"], id);
        }
    }
    let (_, start) = request(&s, "POST", "/auth/start", "", json!({}), 200).await;
    let url = url::Url::parse(start["url"].as_str().unwrap()).unwrap();
    let state = url.query_pairs().find(|(k, _)| k == "state").unwrap().1;
    let cancelled = format!("/v1/auth/google/callback?state={state}&error=access_denied");
    let (headers, _) = request(&s, "GET", &cancelled, "", Value::Null, 303).await;
    assert_eq!(
        headers["location"],
        format!("{}?error=oauth_failed", s.config.origin)
    );
    request(&s, "GET", &cancelled, "", Value::Null, 401).await;
}

#[tokio::test]
async fn consent_exchange_refresh_and_replay() {
    let (s, _) = fixture().await;
    request(
        &s,
        "POST",
        "/auth/start",
        "",
        json!({"redirect":"https://evil.example"}),
        400,
    )
    .await;
    let begin = request(
        &s,
        "POST",
        "/auth/start",
        "u",
        json!({"redirect":"http://127.0.0.1:1234/callback"}),
        200,
    )
    .await
    .1;
    let url = url::Url::parse(begin["url"].as_str().unwrap()).unwrap();
    let state = url.query_pairs().find(|(k, _)| k == "state").unwrap().1;
    let callback = format!("/v1/auth/google/callback?state={state}&code=foo");
    let headers = request(&s, "GET", &callback, "", Value::Null, 303).await.0;
    request(&s, "GET", &callback, "", Value::Null, 401).await;
    let code = headers["location"]
        .to_str()
        .unwrap()
        .split_once("?code=")
        .unwrap()
        .1;
    request(
        &s,
        "POST",
        "/auth/exchange",
        "u",
        json!({"code":code,"proof":"wrong"}),
        401,
    )
    .await;
    let body = json!({"code":code,"proof":begin["proof"]});
    let login = request(&s, "POST", "/auth/exchange", "u", body.clone(), 200)
        .await
        .1;
    request(&s, "POST", "/auth/exchange", "u", body, 401).await;
    let session = login["session"].as_str().unwrap();
    let me = request(&s, "GET", "/session", session, Value::Null, 200)
        .await
        .1;
    assert_eq!(me["accounts"][2]["email"], "one@example.org");
    assert_eq!(
        me["accounts"][2]["picture"],
        "https://lh3.googleusercontent.com/a/example"
    );
    assert!(!me.to_string().contains("secret"));
    let stored: Vec<u8> =
        sqlx::query_scalar("SELECT refresh FROM accounts WHERE google_id='google1'")
            .fetch_one(&s.db)
            .await
            .unwrap();
    assert_ne!(stored, b"refresh-secret");
    assert!(s.vault.open("refresh/b", &stored).is_err());
    let access = request(&s, "POST", "/accounts/a/access", session, Value::Null, 200)
        .await
        .1;
    assert_eq!(access["token"], "access-secret");
    assert!(!access.to_string().contains("refresh"));
}

#[tokio::test]
async fn ownership_order_and_logout() {
    let (s, _) = fixture().await;
    request(&s, "GET", "/accounts/a?token=u", "", Value::Null, 401).await;
    for verb in ["GET", "POST", "DELETE"] {
        request(&s, verb, "/accounts/a", "v", Value::Null, 403).await;
    }
    request(&s, "PUT", "/accounts/order", "u", json!(["c"]), 400).await;
    request(&s, "PUT", "/accounts/order", "u", json!(["b"]), 204).await;
    let accounts = request(&s, "GET", "/session", "u", Value::Null, 200)
        .await
        .1;
    assert_eq!(accounts["accounts"][0]["id"], "b");
    for path in ["/accounts/a", "/accounts/b", "/session"] {
        request(&s, "DELETE", path, "u", Value::Null, 204).await;
    }
    request(&s, "GET", "/session", "u", Value::Null, 401).await;
}

#[tokio::test]
async fn account_data_and_queue() {
    let (s, sends) = fixture().await;
    for name in ["hello", "edited"] {
        change(
            &s,
            json!({"action":"snippet","id":"1","name":name,"html":"hello"}),
            204,
        )
        .await
    }
    change(&s, json!({"action":"preferences","voice":"plain"}), 204).await;
    let snap = snapshot(&s).await;
    assert_eq!(snap["snippets"][0]["name"], "edited");
    assert_eq!(snap["preferences"]["voice"], "plain");
    change(&s, json!({"action":"delete_snippet","id":"1"}), 204).await;
    for id in ["fire", "reply", "cancel"] {
        change(&s,json!({"action":"remind","id":id,"thread":"t","mode":"always","due":1,"cancel_on_reply":id=="reply"}),204).await;
    }
    change(&s, json!({"action":"cancel","id":"cancel"}), 204).await;
    for (id, raw) in [
        ("scheduled", Some("YWJj")),
        ("scheduled", Some("YWJj")),
        ("metadata", None),
    ] {
        change(
            &s,
            json!({"action":"schedule","id":id,"thread":"","due":1,"raw":raw}),
            204,
        )
        .await;
    }
    let draft = json!({"action":"auto_draft","thread":"t","mode":"response"});
    change(&s, draft.clone(), 204).await;
    assert!(!snapshot(&s).await.to_string().contains("YWJj"));
    let (a, b) = tokio::join!(worker::tick(&s), worker::tick(&s));
    a.unwrap();
    b.unwrap();
    assert_eq!(sends.load(Ordering::SeqCst), 1);
    let snap = snapshot(&s).await;
    let jobs = snap["jobs"].as_array().unwrap();
    assert_eq!(jobs.len(), 5);
    for state in ["fired", "cancelled", "ready", "due", "sent"] {
        assert!(jobs.iter().any(|j| j["state"] == state), "{jobs:?}")
    }
    assert!(snap["snippets"].as_array().unwrap().is_empty());
    change(&s, json!({"action":"claim_draft","thread":"t"}), 204).await;
    change(&s, draft, 409).await;
    change(
        &s,
        json!({"action":"auto_draft","thread":"missing","mode":"response"}),
        204,
    )
    .await;
    worker::tick(&s).await.unwrap();
    assert!(snapshot(&s).await.to_string().contains("failed"));
}

#[tokio::test]
async fn tracking_and_expiration() {
    let (s, _) = fixture().await;
    for (target, expected) in [
        (Some("javascript:evil"), 400),
        (Some("https://example.org"), 200),
        (None, 200),
    ] {
        let res = request(
            &s,
            "POST",
            "/accounts/a/links",
            "u",
            json!({"message":"m","thread":"t","recipient":"x","target":target}),
            expected,
        )
        .await
        .1;
        if expected != 200 {
            continue;
        }
        let path = res["path"].as_str().unwrap();
        let h = request(
            &s,
            "GET",
            path,
            "",
            Value::Null,
            if target.is_some() { 303 } else { 200 },
        )
        .await
        .0;
        assert_eq!(h["cache-control"], "no-store");
        if target.is_some() {
            assert_eq!(h["location"], "https://example.org/");
            sqlx::query("UPDATE links SET expires=0")
                .execute(&s.db)
                .await
                .unwrap();
            request(&s, "GET", path, "", Value::Null, 404).await;
        } else {
            assert_eq!(h["content-type"], "image/gif")
        }
    }
    worker::tick(&s).await.unwrap();
    assert_eq!(snapshot(&s).await["opens"].as_array().unwrap().len(), 2);
}

#[tokio::test]
async fn push_to_scoped_socket() {
    use futures_util::{SinkExt, StreamExt};
    use tokio_tungstenite::{connect_async, tungstenite::Message};
    let (s, _) = fixture().await;
    let root = serve(routes(s.clone())).await.replace("http:", "ws:");
    let (mut ws, _) = connect_async(format!("{root}/events?account=a"))
        .await
        .unwrap();
    ws.send(Message::text("u")).await.unwrap();
    assert_eq!(ws.next().await.unwrap().unwrap(), Message::text("ready"));
    s.notify("c", "foreign", "");
    s.notify("b", "wrong-filter", "");
    let body = json!({"message":{"data":STANDARD.encode(br#"{"emailAddress":"a@test.org","historyId":42}"#)}});
    request(&s, "POST", "/push", "", body.clone(), 403).await;
    request(&s, "POST", "/push?token=push", "", body, 204).await;
    tokio::time::timeout(Duration::from_secs(2), async {
        while let Some(Ok(msg)) = ws.next().await {
            if let Message::Text(t) = msg {
                let signal: Signal = serde_json::from_str(&t).unwrap();
                assert_eq!(signal.history.as_deref(), Some("42"));
                return;
            }
        }
        panic!("The socket closed.")
    })
    .await
    .unwrap();
}

#[tokio::test]
async fn restart_recognizes_an_already_inserted_reminder() {
    // There is deliberately no insert handler. A second insert fails this test.
    let gmail = serve(Router::new().route(
        "/threads/t",
        get(|| async {
            Json(json!({"messages":[
                {"payload":{"headers":[{"name":"Message-ID","value":"<parent@example.org>"}]}},
                {"internalDate":"100000","payload":{"headers":[
                    {"name":"From","value":"Iridium Reminder <reminder@iridium.invalid>"},
                    {"name":"X-Iridium-Reminder","value":digest("a/r")}
                ]}}
            ]}))
        }),
    ))
    .await;
    let dir = tempfile::tempdir().unwrap();
    let path = dir.path().join("test.db");
    let db = path.to_str().unwrap();
    let key = secrets::key(db).unwrap();
    let s = Service::start(Config::load(), db, &key).await.unwrap();
    sqlx::query("INSERT INTO accounts(id,owner,email,google_id,name,picture,position,access,refresh,expires) VALUES('a','u','a@test.org','a','','',0,?,X'',?)")
        .bind(s.vault.seal("access/a","test").unwrap()).bind(now()+3600).execute(&s.db).await.unwrap();
    sqlx::query("INSERT INTO jobs(account,id,kind,thread,due,state,created,updated,cancel_on_reply) VALUES('a','r','reminder','t',1,'running',1,1,1)")
        .execute(&s.db).await.unwrap();
    s.db.close().await;
    let s = Service::start(
        Config {
            gmail,
            topic: String::new(),
            ..Config::load()
        },
        db,
        &key,
    )
    .await
    .unwrap();
    worker::tick(&s).await.unwrap();
    let state: String = sqlx::query_scalar("SELECT state FROM jobs")
        .fetch_one(&s.db)
        .await
        .unwrap();
    assert_eq!(state, "fired");
}

#[tokio::test]
async fn restart_does_not_resend_ambiguous_jobs() {
    let dir = tempfile::tempdir().unwrap();
    let path = dir.path().join("test.db");
    let db = path.to_str().unwrap();
    let key = secrets::key(db).unwrap();
    let s = Service::start(Config::load(), db, &key).await.unwrap();
    sqlx::raw_sql("INSERT INTO accounts(id,owner,email,google_id,name,picture,position,access,refresh,expires) VALUES('a','u','a','a','','',0,X'',X'',0);
        INSERT INTO jobs(account,id,kind,thread,due,state,created,updated) VALUES('a','x','send','',1,'running',0,0);").execute(&s.db).await.unwrap();
    s.db.close().await;
    assert_eq!(key, secrets::key(db).unwrap());
    assert!(matches!(
        Service::start(Config::load(), db, &random()).await,
        Err(Error::Bad(_))
    ));
    let s = Service::start(Config::load(), db, &key).await.unwrap();
    let state: String = sqlx::query_scalar("SELECT state FROM jobs")
        .fetch_one(&s.db)
        .await
        .unwrap();
    assert_eq!(state, "uncertain");
}

#[tokio::test]
async fn scheduled_messages_are_private_and_stop_on_reply() {
    let (s, sends) = fixture().await;
    let editor =
        json!({"to":"one@example.org","body":"private body","files":[{"name":"test.txt"}]});
    for id in ["reply", "always", "manual"] {
        change(
            &s,
            json!({"action":"schedule","id":id,"raw":"YWJj","thread":"t","due":1,
            "cancel_on_reply":true,"editor":editor.to_string()}),
            204,
        )
        .await;
    }
    assert!(!snapshot(&s).await.to_string().contains("private body"));
    let (_, value) = request(
        &s,
        "POST",
        "/accounts/a/scheduled",
        "u",
        json!("reply"),
        200,
    )
    .await;
    assert_eq!(value, editor);
    request(
        &s,
        "POST",
        "/accounts/a/scheduled",
        "v",
        json!("reply"),
        403,
    )
    .await;
    change(&s, json!({"action":"restore_scheduled","id":"manual"}), 204).await;
    change(
        &s,
        json!({"action":"reschedule","id":"manual","due":2,"cancel_on_reply":false}),
        409,
    )
    .await;
    change(
        &s,
        json!({"action":"reschedule","id":"always","due":2,"cancel_on_reply":false}),
        204,
    )
    .await;
    worker::tick(&s).await.unwrap();
    assert_eq!(sends.load(Ordering::SeqCst), 1);
    for id in ["reply", "manual"] {
        let (_, value) = request(&s, "POST", "/accounts/a/scheduled", "u", json!(id), 200).await;
        assert_eq!(value, editor);
        assert!(
            snapshot(&s).await["jobs"]
                .as_array()
                .unwrap()
                .iter()
                .any(|j| j["id"] == id && j["state"] == "restored")
        );
        change(&s, json!({"action":"forget_restored","id":id}), 204).await;
        request(&s, "POST", "/accounts/a/scheduled", "u", json!(id), 404).await;
    }
    change(&s, json!({"action":"restore_scheduled","id":"always"}), 409).await;
    request(
        &s,
        "POST",
        "/accounts/a/scheduled",
        "u",
        json!("always"),
        404,
    )
    .await;
}

#[tokio::test]
async fn cancelled_delivery_stays_cancelled_after_replay() {
    let (s, sends) = fixture().await;
    let schedule = json!({"action":"schedule","id":"x","thread":"","due":1,"raw":"YWJj"});
    change(&s, schedule.clone(), 204).await;
    let encrypted: Vec<u8> = sqlx::query_scalar("SELECT raw FROM jobs WHERE id='x'")
        .fetch_one(&s.db)
        .await
        .unwrap();
    assert_ne!(encrypted, b"YWJj");
    for _ in 0..2 {
        change(&s, json!({"action":"cancel","id":"x"}), 204).await;
    }
    change(&s, schedule, 204).await;
    worker::tick(&s).await.unwrap();
    assert_eq!(sends.load(Ordering::SeqCst), 0);
    assert!(snapshot(&s).await["jobs"].as_array().unwrap().is_empty());
    let retained: i64 = sqlx::query_scalar("SELECT count(raw) FROM jobs WHERE id='x'")
        .fetch_one(&s.db)
        .await
        .unwrap();
    assert_eq!(retained, 0);
}

#[tokio::test]
async fn revoked_grant_spares_other_accounts_and_expired_sessions_stop() {
    let (s, _) = fixture().await;
    sqlx::query("UPDATE accounts SET refresh=? WHERE id='a'")
        .bind(s.vault.seal("refresh/a", "revoked").unwrap())
        .execute(&s.db)
        .await
        .unwrap();
    request(&s, "POST", "/accounts/a/access", "u", Value::Null, 428).await;
    request(&s, "POST", "/accounts/b/access", "u", Value::Null, 200).await;
    sqlx::query("UPDATE sessions SET expires=0 WHERE owner='u'")
        .execute(&s.db)
        .await
        .unwrap();
    request(&s, "POST", "/accounts/b/access", "u", Value::Null, 401).await;
    request(&s, "GET", "/session", "v", Value::Null, 200).await;
}

#[tokio::test]
async fn worker_distinguishes_rejection_from_ambiguous_delivery() {
    let (s, sends) = fixture().await;
    for (id, raw) in [("failed", "ZmFpbA"), ("uncertain", "dGltZW91dA")] {
        change(
            &s,
            json!({"action":"schedule","id":id,"thread":"","due":1,"raw":raw}),
            204,
        )
        .await;
    }
    worker::tick(&s).await.unwrap();
    worker::tick(&s).await.unwrap();
    assert_eq!(sends.load(Ordering::SeqCst), 2);
    let results = snapshot(&s).await;
    let jobs = results["jobs"].as_array().unwrap();
    assert_eq!(jobs.len(), 2);
    assert!(jobs.iter().all(|j| j["state"] == j["id"]));
    let retained: i64 = sqlx::query_scalar("SELECT count(raw) FROM jobs")
        .fetch_one(&s.db)
        .await
        .unwrap();
    assert_eq!(retained, 0);
}
