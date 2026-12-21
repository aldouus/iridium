use super::*;
use crate::tests::runtime;
#[cfg(target_arch = "wasm32")]
use wasm_bindgen_test::wasm_bindgen_test as test;

#[test]
fn favicon_only_uses_the_first_public_site() {
    for (mailbox, expected) in [
        (
            r#""Jane, A" <jane@NEWS.Mail.Example.CO.UK>, b@other.net"#,
            "example.co.uk",
        ),
        ("Alice <a@sub.customer.github.io>", "customer.github.io"),
        ("a@bücher.de", "xn--bcher-kva.de"),
        ("a@notifications.github.com", "github.com"),
    ] {
        assert_eq!(domain(mailbox).as_deref(), Some(expected), "{mailbox}");
    }
    for mailbox in [
        "",
        "No address",
        "a@localhost",
        "a@internal.local",
        "a@192.168.1.1",
        "a@[::1]",
        "a@co.uk",
        "a@bad..com",
        "a@host.invalid",
        "a@example.com\r\nBcc: b@other.com",
    ] {
        assert!(domain(mailbox).is_none(), "{mailbox}");
    }
}

#[cfg_attr(not(target_arch = "wasm32"), tokio::test)]
#[cfg_attr(target_arch = "wasm32", test)]
async fn favicon_backdrop_follows_the_theme_and_cached_image() {
    use futures::StreamExt;
    let mut rt = runtime((1440., 900.));
    let (wake, mut ready) = futures::channel::mpsc::unbounded();
    rt.state.images = Some(Arc::new(rune::ImageCache::new(Arc::new(move || {
        let _ = wake.unbounded_send(());
    }))));
    rt.state.mail.threads[0].messages[0].from = "sender@example.org".into();
    let position = rt.find("favicon-placeholder-0").unwrap();
    for (color, on_dark, on_light) in [
        ("black", true, false),
        ("white", false, true),
        ("red", false, false),
    ] {
        let svg = format!(
            r#"<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><circle cx="16" cy="16" r="14" fill="{color}"/></svg>"#
        );
        rt.state
            .cache_favicon("example.org".into(), i64::MAX, svg.into_bytes());
        while !rt.state.favicons.decoding.is_empty() {
            ready.next().await.unwrap();
            rt.state.favicons.poll();
        }
        rt.invalidate();
        for (dark, expected) in [(true, on_dark), (false, on_light)] {
            rt.set_system_dark(dark);
            rt.frame(0.);
            let icon = rt
                .elements()
                .into_iter()
                .find(|e| e.key.as_deref() == Some("favicon-0"))
                .unwrap();
            assert_eq!(icon.fill.a > 0., expected, "{color}, dark={dark}");
            assert_eq!(rt.find("favicon-0"), Some(position));
        }
    }
}

#[test]
fn favicon_contrast_ignores_opaque_tiles_and_transparent_edges() {
    let mut pixels = [0, 0, 0, 255].repeat(100);
    assert_eq!(icon_tone(&pixels), IconTone::Other);
    pixels[..4].fill(0);
    assert_eq!(icon_tone(&pixels), IconTone::Other);
    pixels[..80].fill(0);
    assert_eq!(icon_tone(&pixels), IconTone::Dark);
    // A half-transparent white pixel in Rune's premultiplied sRGB format.
    pixels[80..].copy_from_slice(&[188, 188, 188, 128].repeat(80));
    assert_eq!(icon_tone(&pixels), IconTone::Light);
    pixels.fill(0);
    assert_eq!(icon_tone(&pixels), IconTone::Other);
}

#[cfg_attr(not(target_arch = "wasm32"), tokio::test)]
#[cfg_attr(target_arch = "wasm32", test)]
async fn favicon_tracks_the_displayed_correspondent_without_moving_the_row() {
    use futures::StreamExt;
    for width in [390., 1440.] {
        let mut rt = runtime((width, 844.));
        let (wake, mut ready) = futures::channel::mpsc::unbounded();
        rt.state.images = Some(Arc::new(rune::ImageCache::new(Arc::new(move || {
            let _ = wake.unbounded_send(());
        }))));
        let before = rt.find("favicon-placeholder-0").unwrap();
        let message = &mut rt.state.mail.threads[0].messages[0];
        message.from = "Sam <sam@news.example.com>".into();
        message.to = "Other <other@example.net>".into();
        rt.state.cache_favicon(
            "example.com".into(),
            i64::MAX,
            include_bytes!("../../web/mark.svg").to_vec(),
        );
        if !rt.state.favicons.decoding.is_empty() {
            ready.next().await.unwrap();
        }
        rt.invalidate();
        rt.frame(0.);
        assert_eq!(rt.find("favicon-0"), Some(before));
        assert!(rt.find("favicon-placeholder-1").is_some());
        for sent in [true, false] {
            let message = &mut rt.state.mail.threads[0].messages[0];
            message.sent = sent;
            message.draft = !sent;
            message.to = "other@example.net".into();
            rt.invalidate();
            rt.frame(0.);
            assert!(rt.find("favicon-placeholder-0").is_some());
            rt.state.mail.threads[0].messages[0].to = "a@updates.example.com, b@example.net".into();
            rt.invalidate();
            rt.frame(0.);
            assert_eq!(rt.find("favicon-0"), Some(before));
        }
        assert!(rt.state.favicons.fetching.borrow().is_empty());
    }
}

#[cfg(not(target_arch = "wasm32"))]
#[tokio::test]
async fn favicon_coalesces_downloads_and_caches_missing_icons() {
    use axum::{
        Json, Router,
        http::{HeaderMap, StatusCode},
        routing::post,
    };
    use base64::{Engine, engine::general_purpose::STANDARD};
    use std::sync::Mutex;
    let requests = Arc::new(Mutex::new(Vec::new()));
    let log = requests.clone();
    let app = Router::new().route(
        "/images",
        post(
            move |headers: HeaderMap, Json(value): Json<serde_json::Value>| async move {
                assert_eq!(headers["authorization"], "Bearer fixture");
                let url = value["url"].as_str().unwrap();
                log.lock().unwrap().push(url.to_owned());
                if url.contains("domain=example.org&") {
                    let bytes = STANDARD
                        .decode("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7")
                        .unwrap();
                    Ok(([("content-type", "image/gif")], bytes))
                } else {
                    Err(StatusCode::BAD_GATEWAY)
                }
            },
        ),
    );
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let mut rt = runtime((1440., 900.));
    rt.state.images = Some(Arc::new(rune::ImageCache::new(Arc::new(|| {}))));
    rt.state.device.endpoint = format!("http://{}", listener.local_addr().unwrap());
    rt.state.device.session = "fixture".into();
    rt.state.device.account = "test".into();
    tokio::spawn(async move { axum::serve(listener, app).await.unwrap() });
    for _ in 0..10 {
        for email in [
            "alice@sub.example.org",
            "bob@example.org",
            "user@example.net",
        ] {
            assert!(rt.state.favicon(email).is_none());
        }
    }
    assert_eq!(rt.state.favicons.fetching.borrow().len(), 2);
    // Process the favicon completions without starting a mailbox sync.
    rt.state.net.loading = true;
    tokio::time::timeout(Duration::from_secs(5), async {
        while !rt.state.favicons.settled() {
            tokio::time::sleep(Duration::from_millis(5)).await;
            rt.frame(1. / 60.);
        }
    })
    .await
    .unwrap();
    rt.state.net.loading = false;
    assert!(rt.state.favicon("other@example.org").is_some());
    assert!(rt.state.favicon("other@example.net").is_none());
    assert!(rt.state.favicons.fetching.borrow().is_empty());
    let mut urls = requests.lock().unwrap().clone();
    urls.sort();
    assert_eq!(
        urls,
        [
            "https://www.google.com/s2/favicons?domain=example.net&sz=64",
            "https://www.google.com/s2/favicons?domain=example.org&sz=64",
        ]
    );
}
