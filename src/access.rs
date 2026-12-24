//! Interactive Access authentication for the hosted Apple clients. No token
//! enters the device database, the web UI, a URL, or a Google request.
use crate::network::{Failure, Result};
use futures::channel::oneshot;
use reqwest::{
    RequestBuilder, Response, Url,
    header::{COOKIE, HeaderValue, LOCATION},
};
use std::{
    sync::Mutex,
    time::{Duration, Instant},
};

#[derive(Default)]
struct Login {
    prompt: Option<fn()>,
    cookie: Option<HeaderValue>,
    waiters: Vec<oneshot::Sender<Option<HeaderValue>>>,
    cancelled: Option<Instant>,
}

static LOGIN: Mutex<Login> = Mutex::new(Login {
    prompt: None,
    cookie: None,
    waiters: Vec::new(),
    cancelled: None,
});

pub fn configure_access(prompt: fn()) {
    LOGIN.lock().unwrap().prompt = Some(prompt);
}

fn cookie_header(value: &[u8]) -> Option<HeaderValue> {
    if value.is_empty()
        || value.len() > 16384
        || !value
            .iter()
            .all(|c| c.is_ascii_alphanumeric() || b"-_.".contains(c))
    {
        return None;
    }
    let mut header = HeaderValue::from_bytes(&[b"CF_Authorization=", value].concat()).ok()?;
    header.set_sensitive(true);
    Some(header)
}

pub fn finish_access(value: &[u8]) {
    let mut state = LOGIN.lock().unwrap();
    state.finish(cookie_header(value));
}

impl Login {
    fn finish(&mut self, value: Option<HeaderValue>) {
        self.cancelled = value.is_none().then(Instant::now);
        self.cookie.clone_from(&value);
        for waiter in self.waiters.drain(..) {
            let _ = waiter.send(value.clone());
        }
    }

    fn challenge(
        &mut self,
        rejected: Option<&HeaderValue>,
        interactive: bool,
    ) -> Option<oneshot::Receiver<Option<HeaderValue>>> {
        let prompt = self.prompt?;
        let (tx, rx) = oneshot::channel();
        // A concurrent request may have finished signing in already.
        if self.cookie.is_some() && self.cookie.as_ref() != rejected {
            let _ = tx.send(self.cookie.clone());
            return Some(rx);
        }
        // Background sync must not reopen a sheet the user just cancelled.
        if !interactive
            && self
                .cancelled
                .is_some_and(|at| at.elapsed() < Duration::from_secs(300))
        {
            return None;
        }
        self.cookie = None;
        self.waiters.retain(|tx| !tx.is_canceled());
        let start = self.waiters.is_empty();
        self.waiters.push(tx);
        if start {
            // The native callback schedules presentation on the main queue.
            prompt();
        }
        Some(rx)
    }
}

fn hosted(url: &Url) -> bool {
    url.scheme() == "https"
        && url.host_str() == Some("api.iridium.email")
        && url.port().is_none()
        && url.username().is_empty()
        && url.password().is_none()
}

fn challenge_url(url: &Url) -> bool {
    url.scheme() == "https"
        && url
            .host_str()
            .is_some_and(|h| h.ends_with(".cloudflareaccess.com"))
        && url.port().is_none()
        && url.path() == "/cdn-cgi/access/login/api.iridium.email"
}

pub(crate) fn redirects() -> reqwest::redirect::Policy {
    reqwest::redirect::Policy::custom(|attempt| {
        if attempt.previous().iter().any(hosted) || attempt.previous().len() >= 10 {
            attempt.stop()
        } else {
            attempt.follow()
        }
    })
}

fn required() -> Failure {
    // Keep queued operations and the Iridium session when Access expires.
    Failure {
        code: 503,
        message: "Sign in to Cloudflare Access to resume sync.".into(),
    }
}

pub(crate) async fn send(builder: RequestBuilder) -> Result<Response> {
    let (client, request) = builder.build_split();
    let mut request = request?;
    if !hosted(request.url()) {
        return Ok(client.execute(request).await?);
    }
    if let Some(cookie) = LOGIN.lock().unwrap().cookie.clone() {
        request.headers_mut().insert(COOKIE, cookie);
    }
    let response = client
        .execute(request.try_clone().ok_or_else(required)?)
        .await?;
    // Retry only a verified Access challenge. Network and delivery failures
    // must keep their original semantics, particularly on POST requests.
    if response.status() != 302
        || !response
            .headers()
            .get(LOCATION)
            .and_then(|v| v.to_str().ok())
            .and_then(|v| Url::parse(v).ok())
            .as_ref()
            .is_some_and(challenge_url)
    {
        return Ok(response);
    }
    drop(response);
    let pending = LOGIN
        .lock()
        .unwrap()
        .challenge(
            request.headers().get(COOKIE),
            request.url().path() == "/auth/start",
        )
        .ok_or_else(required)?;
    let cookie = pending.await.ok().flatten().ok_or_else(required)?;
    request.headers_mut().insert(COOKIE, cookie);
    let response = client.execute(request).await?;
    if response.status().is_redirection() {
        return Err(required());
    }
    Ok(response)
}

// Use a single handshake on Apple platforms so a
// login redirect never receives an application cookie or Iridium session.
pub(crate) fn connect(
    url: String,
    session: String,
    wake: rune::Waker,
) -> Option<(oneshot::Sender<()>, ewebsock::WsReceiver)> {
    use ewebsock::{WsEvent, WsMessage, WsReceiver};
    use futures::{SinkExt, StreamExt, future::select};
    use tokio_tungstenite::{
        connect_async,
        tungstenite::{Message, client::IntoClientRequest},
    };
    let mut request = url.into_client_request().ok()?;
    if request.uri().scheme_str() == Some("wss")
        && request.uri().authority()?.as_str() == "api.iridium.email"
        && let Some(cookie) = LOGIN.lock().unwrap().cookie.clone()
    {
        request.headers_mut().insert(COOKIE, cookie);
    }
    let (guard, cancel) = oneshot::channel();
    let (rx, mut event) = WsReceiver::new_with_callback(move || wake());
    crate::session::spawn(async move {
        let emit = &mut event;
        let feed = async move {
            let Ok(Ok((mut socket, _))) =
                tokio::time::timeout(Duration::from_secs(25), connect_async(request)).await
            else {
                return;
            };
            if socket.send(Message::Text(session.into())).await.is_err() {
                return;
            }
            while let Some(Ok(message)) = socket.next().await {
                match message {
                    Message::Text(text) => {
                        if emit(WsEvent::Message(WsMessage::Text(text.to_string()))).is_break() {
                            break;
                        }
                    }
                    Message::Close(_) => break,
                    _ => (),
                }
            }
        };
        let _ = select(Box::pin(feed), cancel).await;
        let _ = event(WsEvent::Closed);
    });
    Some((guard, rx))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn restricts_credentials_to_iridium_and_recognizes_the_access_redirect() {
        assert!(hosted(
            &Url::parse("https://api.iridium.email/accounts/one/access").unwrap()
        ));
        for url in [
            "https://api.iridium.email.evil.test/",
            "https://gmail.googleapis.com/",
            "http://api.iridium.email/",
            "https://api.iridium.email:4433/",
        ] {
            assert!(!hosted(&Url::parse(url).unwrap()));
        }
        let redirect = "https://team.cloudflareaccess.com/cdn-cgi/access/login/api.iridium.email?redirect_url=%2F";
        assert!(challenge_url(&Url::parse(redirect).unwrap()));
        assert!(!challenge_url(
            &Url::parse(&redirect.replace("cloudflareaccess.com", "example.net")).unwrap()
        ));
        assert!(cookie_header(b"one.two.three").unwrap().is_sensitive());
        assert!(cookie_header(b"one; token=two").is_none());
        assert!(cookie_header(b"one\r\nX-Header: danger").is_none());
    }

    #[test]
    fn shares_a_single_prompt_and_respects_cancellation() {
        use std::sync::atomic::{AtomicUsize, Ordering};
        static PROMPTS: AtomicUsize = AtomicUsize::new(0);
        let mut state = Login {
            prompt: Some(|| {
                PROMPTS.fetch_add(1, Ordering::Relaxed);
            }),
            ..Login::default()
        };
        let mut first = state.challenge(None, false).unwrap();
        let mut second = state.challenge(None, false).unwrap();
        assert_eq!(PROMPTS.load(Ordering::Relaxed), 1);
        let cookie = cookie_header(b"test");
        state.finish(cookie.clone());
        assert_eq!(first.try_recv().unwrap(), Some(cookie.clone()));
        assert_eq!(second.try_recv().unwrap(), Some(cookie.clone()));
        assert_eq!(
            state.challenge(None, false).unwrap().try_recv().unwrap(),
            Some(cookie.clone())
        );
        assert_eq!(PROMPTS.load(Ordering::Relaxed), 1);
        let mut rejected = state.challenge(cookie.as_ref(), false).unwrap();
        state.finish(None);
        assert_eq!(rejected.try_recv().unwrap(), Some(None));
        assert!(state.challenge(None, false).is_none());
        assert!(state.challenge(None, true).is_some());
    }

    #[tokio::test]
    async fn sends_session_after_the_handshake_and_stops_when_the_account_changes() {
        use ewebsock::{WsEvent, WsMessage};
        use futures::{SinkExt, StreamExt};
        use tokio_tungstenite::{accept_async, tungstenite::Message};

        let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
        let url = format!("ws://{}/events?account=one", listener.local_addr().unwrap());
        let (guard, inbox) =
            connect(url, "test-session".into(), std::sync::Arc::new(|| {})).unwrap();
        tokio::time::timeout(Duration::from_secs(5), async {
            let (stream, _) = listener.accept().await.unwrap();
            let mut server = accept_async(stream).await.unwrap();
            let first = server.next().await.unwrap().unwrap();
            assert_eq!(first, Message::Text("test-session".into()));
            server.send(Message::Text("ready".into())).await.unwrap();
            loop {
                if let Some(event) = inbox.try_recv() {
                    assert!(
                        matches!(event, WsEvent::Message(WsMessage::Text(text)) if text == "ready")
                    );
                    break;
                }
                tokio::task::yield_now().await;
            }
            drop(guard);
            assert!(!matches!(server.next().await, Some(Ok(Message::Text(_)))));
        })
        .await
        .unwrap();
    }

    #[tokio::test]
    #[ignore = "requires the hosted Cloudflare Access policy"]
    async fn hosted_access_prompts_and_cancellation_preserves_the_session() {
        configure_access(|| {
            std::thread::spawn(|| finish_access(&[]));
        });
        let client = reqwest::Client::builder()
            .redirect(redirects())
            .timeout(Duration::from_secs(15))
            .build()
            .unwrap();
        let result = tokio::time::timeout(
            Duration::from_secs(20),
            send(client.get("https://api.iridium.email/healthz")),
        )
        .await
        .unwrap();
        let failure = result.unwrap_err();
        assert_eq!(failure.code, 503);
        assert!(failure.retry());
        assert!(!failure.needs_login());
        let mut state = LOGIN.lock().unwrap();
        assert!(state.cancelled.is_some() && state.waiters.is_empty());
        *state = Login::default();
    }
}
