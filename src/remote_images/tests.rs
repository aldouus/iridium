use super::*;
use crate::{commands::Command, demo, mail::ImageSource, mime, tests::runtime};
use axum::{
    Json, Router,
    http::{HeaderMap, StatusCode},
    routing::post,
};
use rune::Runtime;
use std::{
    sync::{Arc, Mutex},
    time::Duration,
};

const COVER: &str = "https://example.org/cover.png";

async fn fixture() -> (Runtime<State>, Arc<Mutex<Vec<String>>>) {
    let requests = Arc::new(Mutex::new(Vec::new()));
    let log = requests.clone();
    let app = Router::new().route(
        "/images",
        post(
            move |headers: HeaderMap, Json(data): Json<serde_json::Value>| async move {
                assert_eq!(headers["authorization"], "Bearer fixture");
                let url = data["url"].as_str().unwrap();
                log.lock().unwrap().push(url.to_owned());
                if url.ends_with("missing.png") {
                    return Err(StatusCode::BAD_GATEWAY);
                }
                Ok((
                    [("content-type", "image/png")],
                    include_bytes!("../demo/stripe.png").as_slice(),
                ))
            },
        ),
    );
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let mut rt = runtime((1440., 1000.));
    rt.state.device.endpoint = format!("http://{}", listener.local_addr().unwrap());
    rt.state.device.session = "fixture".into();
    rt.state.device.account = "test".into();
    rt.state.images = Some(Arc::new(rune::ImageCache::new(Arc::new(|| {}))));
    // Process completions without syncing the synthetic mailbox.
    rt.state.net.loading = true;
    tokio::spawn(async move { axum::serve(listener, app).await.unwrap() });
    (rt, requests)
}

async fn settle(rt: &mut Runtime<State>) {
    rt.invalidate();
    tokio::time::timeout(Duration::from_secs(5), async {
        loop {
            rt.frame(1. / 60.);
            if rt.state.remote_images.pending.borrow().is_empty()
                && rt.state.attachment_images.settled()
            {
                return;
            }
            tokio::time::sleep(Duration::from_millis(5)).await;
        }
    })
    .await
    .unwrap();
}

#[tokio::test]
async fn external_images_load_only_for_revealed_content_and_retry_manually() {
    let (mut rt, requests) = fixture().await;
    let thread = &mut rt.state.mail.threads[6];
    mime::layout::decode(
        r#"<img src="https://example.org/earlier.png">"#,
        &Default::default(),
        &mut thread.messages[0],
    );
    mime::layout::decode(
        r#"<div>New reply</div>
        <img src="https://example.org/visible.png">
        <img src="https://example.org/visible.png">
        <img src="https://example.org/missing.png">
        <blockquote type="cite"><img src="https://example.org/history.png"></blockquote>"#,
        &Default::default(),
        &mut thread.messages[1],
    );
    let missing = format!(
        "inline-1-{}",
        thread.messages[1].inline.as_ref().unwrap()[2].line
    );
    settle(&mut rt).await;
    assert!(requests.lock().unwrap().is_empty());
    rt.state.open(6);
    for _ in 0..3 {
        settle(&mut rt).await;
    }
    let mut logged = requests.lock().unwrap().clone();
    logged.sort();
    assert_eq!(
        logged,
        [
            "https://example.org/missing.png",
            "https://example.org/visible.png"
        ]
    );
    assert!(matches!(
        rt.state.message_image("https://example.org/visible.png"),
        RemoteImage::Ready(_)
    ));
    assert!(rt.state.notice.is_empty());
    rt.click(&missing);
    settle(&mut rt).await;
    assert_eq!(requests.lock().unwrap().len(), 3);
    assert!(rt.state.notice.contains("could not load"));
    rt.click("quoted-text-1");
    settle(&mut rt).await;
    assert_eq!(
        requests.lock().unwrap()[3],
        "https://example.org/history.png"
    );
    rt.click("message-0");
    settle(&mut rt).await;
    assert_eq!(
        requests.lock().unwrap()[4],
        "https://example.org/earlier.png"
    );
}

#[tokio::test]
async fn external_images_switch_controls_event_covers_and_the_open_message() {
    let (mut rt, requests) = fixture().await;
    demo::invitation(&mut rt.state, false);
    let m = &mut rt.state.mail.threads[0].messages[0];
    m.invitations[0].cover = Some(ImageSource::Remote(COVER.into()));
    mime::layout::decode(
        r#"<img src="https://example.org/body.png">"#,
        &Default::default(),
        m,
    );
    rt.state.device.block_external_images = true;
    let i = rt
        .state
        .settings()
        .iter()
        .position(|(_, c, ..)| matches!(c, Command::Set("images")))
        .unwrap();
    let key = format!("setting-{i}");
    rt.state.settings_cursor = Some(i);
    settle(&mut rt).await;
    assert!(requests.lock().unwrap().is_empty());
    assert!(rt.find("inline-0-0").is_some());
    rt.click("invite-0-0-cover");
    settle(&mut rt).await;
    assert_eq!(*requests.lock().unwrap(), [COVER]);
    assert!(rt.find("invite-0-0-cover").is_none());
    rt.click(&key);
    settle(&mut rt).await;
    assert_eq!(
        *requests.lock().unwrap(),
        [COVER, "https://example.org/body.png"]
    );
    rt.click(&key);
    settle(&mut rt).await;
    assert!(rt.find("invite-0-0-cover").is_some());
    assert!(rt.state.remote_images.results.is_empty());
    rt.click("inline-0-0");
    settle(&mut rt).await;
    assert_eq!(requests.lock().unwrap().len(), 3);
    assert_eq!(requests.lock().unwrap()[2], "https://example.org/body.png");
    assert!(rt.state.device.block_external_images);
}

#[tokio::test]
async fn external_images_bound_parallel_requests_and_release_the_thread_cache() {
    let (mut rt, requests) = fixture().await;
    let count = MAX_DOWNLOADS * 2 + 1;
    let html = (0..count)
        .map(|i| format!(r#"<img src="https://example.org/{i}.png">"#))
        .collect::<String>();
    mime::layout::decode(
        &html,
        &Default::default(),
        &mut rt.state.mail.threads[0].messages[0],
    );
    rt.state.open(0);
    rt.invalidate();
    rt.frame(0.);
    assert_eq!(rt.state.remote_images.pending.borrow().len(), MAX_DOWNLOADS);
    settle(&mut rt).await;
    assert_eq!(requests.lock().unwrap().len(), count);
    assert_eq!(rt.state.remote_images.results.len(), count);
    rt.state.remote_images.bytes = AUTO_LOAD_BUDGET;
    assert!(matches!(rt.state.message_image(COVER), RemoteImage::Manual));
    rt.state.load_external_image(COVER);
    let pending = rt.state.remote_images.pending.borrow()[COVER].clone();
    rt.state.back();
    assert!(pending.is_aborted());
    assert!(rt.state.remote_images.pending.borrow().is_empty());
    assert!(rt.state.remote_images.results.is_empty());
    assert_eq!(rt.state.remote_images.bytes, 0);
}
