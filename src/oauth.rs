//! Native sign-in keeps the proof and original account session in memory.
//! Only the one-use Iridium grant crosses the browser boundary.
use crate::network::{Api, Failure, Result};
use rune::Tx;

#[cfg(target_vendor = "apple")]
pub use browser::{configure, finish};

fn failed(message: &str) -> Failure {
    Failure {
        code: 400,
        message: message.into(),
    }
}

pub(crate) struct Login {
    api: Api,
    proof: String,
    url: String,
    browser: browser::Browser,
}

impl Login {
    pub async fn begin(api: Api) -> Result<Self> {
        let browser = browser::Browser::new().await?;
        let (url, proof) = api.begin(Some(browser.callback())).await?;
        Ok(Self {
            api,
            proof,
            url,
            browser,
        })
    }

    pub fn open(self, tx: &mut Tx) -> impl Future<Output = Result<(String, String)>> + use<> {
        let grant = self.browser.open(&self.url, tx);
        async move {
            let code = grant.await?;
            self.api.exchange(self.proof, code).await
        }
    }
}

#[cfg(target_vendor = "apple")]
mod browser {
    use super::*;
    use futures::channel::oneshot;
    use iridium_types::APPLE_CALLBACK;
    use std::sync::{Mutex, OnceLock};

    static OPEN: OnceLock<fn(&str)> = OnceLock::new();
    static PENDING: Mutex<Option<oneshot::Sender<Result<String>>>> = Mutex::new(None);

    pub fn configure(open: fn(&str)) {
        let _ = OPEN.set(open);
    }

    fn grant(url: &str) -> Result<String> {
        let code = url
            .strip_prefix(APPLE_CALLBACK)
            .and_then(|query| query.strip_prefix("?code="))
            .filter(|code| {
                !code.is_empty()
                    && code
                        .bytes()
                        .all(|b| b.is_ascii_alphanumeric() || matches!(b, b'-' | b'_'))
            });
        code.map(str::to_owned)
            .ok_or_else(|| failed("Google sign-in did not complete."))
    }

    pub fn finish(url: &str) {
        if let Some(reply) = PENDING.lock().unwrap().take() {
            let _ = reply.send(grant(url));
        }
    }

    pub(super) struct Browser;

    impl Browser {
        pub async fn new() -> Result<Self> {
            Ok(Self)
        }
        pub fn callback(&self) -> &'static str {
            APPLE_CALLBACK
        }
        pub fn open(self, url: &str, _: &mut Tx) -> impl Future<Output = Result<String>> + use<> {
            let url = url.to_owned();
            async move {
                let start = OPEN
                    .get()
                    .ok_or_else(|| failed("Google sign-in is unavailable."))?;
                let (sender, receiver) = oneshot::channel();
                {
                    let mut pending = PENDING.lock().unwrap();
                    if pending.is_some() {
                        return Err(failed("Finish the current Google sign-in first."));
                    }
                    *pending = Some(sender);
                }
                start(&url);
                receiver
                    .await
                    .map_err(|_| failed("Google sign-in did not complete."))?
            }
        }
    }

    #[test]
    fn apple_callback_accepts_only_the_registered_return_and_one_grant() {
        assert_eq!(
            grant("email.iridium.mail:/oauth/google?code=abc-123_").unwrap(),
            "abc-123_"
        );
        for invalid in [
            "",
            "email.iridium.mail:/oauth/google?error=oauth_failed",
            "email.iridium.mail://other/oauth/google?code=abc",
            "email.iridium.mail:/oauth/google?code=",
            "email.iridium.mail:/oauth/google?code=a&code=b",
            "https://example.com/?code=abc",
        ] {
            assert!(grant(invalid).is_err());
        }
    }
}

#[cfg(not(target_vendor = "apple"))]
use loopback as browser;

#[cfg(any(test, not(target_vendor = "apple")))]
mod loopback {
    use super::*;
    use axum::{
        Router,
        extract::Query,
        http::{HeaderMap, StatusCode, header},
        routing::get,
    };
    use std::{
        collections::HashMap,
        sync::{Arc, Mutex},
        time::Duration,
    };
    use tokio::{net::TcpListener, sync::oneshot};

    pub(super) struct Browser {
        listener: TcpListener,
        redirect: String,
        path: String,
        host: String,
    }

    impl Browser {
        pub async fn new() -> Result<Self> {
            let error = |_| failed("Iridium could not open a local sign-in port.");
            let listener = TcpListener::bind("127.0.0.1:0").await.map_err(error)?;
            let host = listener.local_addr().map_err(error)?.to_string();
            let path = format!("/oauth/{}", uuid::Uuid::new_v4());
            let redirect = format!("http://{host}{path}");
            Ok(Self {
                listener,
                redirect,
                path,
                host,
            })
        }
        pub fn callback(&self) -> &str {
            &self.redirect
        }
        #[cfg(not(target_vendor = "apple"))]
        pub fn open(self, url: &str, tx: &mut Tx) -> impl Future<Output = Result<String>> + use<> {
            let opened = tx.open_url(url).is_ok();
            async move {
                if !opened {
                    return Err(failed("The browser could not open Google sign-in."));
                }
                self.receive().await
            }
        }
        async fn receive(self) -> Result<String> {
            let (sender, receiver) = oneshot::channel();
            let reply = Arc::new(Mutex::new(Some(sender)));
            let app = Router::new().route(
                &self.path,
                get(
                    move |headers: HeaderMap, Query(query): Query<HashMap<String, String>>| {
                        let reply = reply.clone();
                        let host = self.host.clone();
                        async move {
                            if headers.get(header::HOST).and_then(|h| h.to_str().ok())
                                != Some(host.as_str())
                            {
                                return Err(StatusCode::BAD_REQUEST);
                            }
                            let code = query.get("code").filter(|c| !c.is_empty()).cloned();
                            if code.is_none() && !query.contains_key("error") {
                                return Err(StatusCode::BAD_REQUEST);
                            }
                            let _ = reply
                                .lock()
                                .unwrap()
                                .take()
                                .ok_or(StatusCode::GONE)?
                                .send(code);
                            Ok((
                                [(header::CACHE_CONTROL, "no-store")],
                                "Return to Iridium to continue.",
                            ))
                        }
                    },
                ),
            );
            let (send, result) = oneshot::channel();
            let server = axum::serve(self.listener, app).with_graceful_shutdown(async move {
                let _ = send.send(receiver.await.ok().flatten());
            });
            tokio::time::timeout(Duration::from_secs(600), server)
                .await
                .map_err(|_| failed("Google sign-in expired."))?
                .map_err(|_| failed("Iridium could not finish Google sign-in."))?;
            result
                .await
                .ok()
                .flatten()
                .ok_or_else(|| failed("Google sign-in did not complete."))
        }
    }

    #[tokio::test]
    async fn loopback_receives_a_grant_once() {
        let browser = Browser::new().await.unwrap();
        let target = format!("{}?code=sample", browser.callback());
        let waiting = tokio::spawn(browser.receive());
        let response = reqwest::get(&target).await.unwrap();
        assert_eq!(response.status(), StatusCode::OK);
        assert!(!response.text().await.unwrap().contains("sample"));
        assert_eq!(waiting.await.unwrap().unwrap(), "sample");
    }
}
