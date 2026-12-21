use crate::auth::User;
use axum::{
    Json,
    http::{StatusCode, header},
    response::{IntoResponse, Response},
};
use std::{net::IpAddr, time::Duration};
use url::Url;

const LIMIT: usize = 8 * 1024 * 1024;
const FAILED: StatusCode = StatusCode::BAD_GATEWAY;
const INVALID: StatusCode = StatusCode::BAD_REQUEST;

#[derive(serde::Deserialize)]
pub struct ImageRequest {
    url: String,
}

pub async fn load(_: User, Json(input): Json<ImageRequest>) -> Result<Response, StatusCode> {
    let url = Url::parse(&input.url).map_err(|_| INVALID)?;
    tokio::time::timeout(Duration::from_secs(12), download(url))
        .await
        .map_err(|_| StatusCode::GATEWAY_TIMEOUT)?
}

// Reject special-use networks, including IPv6 transition and mapped addresses.
fn public(ip: IpAddr) -> bool {
    match ip {
        IpAddr::V4(v) => !matches!(
            v.octets(),
            [0 | 10 | 127 | 224..=255, ..]
                | [100, 64..=127, ..]
                | [169, 254, ..]
                | [172, 16..=31, ..]
                | [192, 168, ..]
                | [192, 0, 0 | 2, _]
                | [192, 88, 99, _]
                | [198, 18 | 19, ..]
                | [198, 51, 100, _]
                | [203, 0, 113, _]
        ),
        IpAddr::V6(v) => {
            matches!(v.segments(), [0x2000..=0x3fff, ..])
                && !matches!(
                    v.segments(),
                    [0x2001, 0..=0x1ff | 0xdb8, ..] | [0x2002, ..] | [0x3fff, 0..=0xfff, ..]
                )
        }
    }
}

async fn download(mut url: Url) -> Result<Response, StatusCode> {
    for _ in 0..=3 {
        if url.scheme() != "https"
            || url.port_or_known_default() != Some(443)
            || !url.username().is_empty()
            || url.password().is_some()
        {
            return Err(INVALID);
        }
        let host = url.domain().ok_or(INVALID)?;
        if host.trim_end_matches('.').split('.').count() < 2 || host.ends_with(".local") {
            return Err(INVALID);
        }
        let addresses: Vec<_> = tokio::net::lookup_host((host, 443))
            .await
            .map_err(|_| FAILED)?
            .collect();
        if addresses.is_empty() || addresses.iter().any(|a| !public(a.ip())) {
            return Err(INVALID);
        }
        // Pin the validated DNS answer for this hop. Never forward session headers.
        let client = reqwest::Client::builder()
            .no_proxy()
            .https_only(true)
            .redirect(reqwest::redirect::Policy::none())
            .resolve_to_addrs(host, &addresses)
            .build()
            .map_err(|_| FAILED)?;
        let response = client
            .get(url.clone())
            .header(header::ACCEPT, "image/png,image/jpeg,image/gif,image/webp")
            .send()
            .await
            .map_err(|_| FAILED)?;
        if response.status().is_redirection() {
            let location = response
                .headers()
                .get(header::LOCATION)
                .and_then(|v| v.to_str().ok())
                .ok_or(FAILED)?;
            url = url.join(location).map_err(|_| FAILED)?;
            continue;
        }
        return image(response).await;
    }
    Err(FAILED)
}

async fn image(mut response: reqwest::Response) -> Result<Response, StatusCode> {
    if !response.status().is_success()
        || response
            .content_length()
            .is_some_and(|len| len > LIMIT as u64)
    {
        return Err(FAILED);
    }
    let mut bytes = Vec::new();
    while let Some(data) = response.chunk().await.map_err(|_| FAILED)? {
        if data.len() > LIMIT - bytes.len() {
            return Err(FAILED);
        }
        bytes.extend_from_slice(&data);
    }
    // Some image servers send application/octet-stream. Only serve known raster formats.
    let mime = match bytes.as_slice() {
        [0xff, 0xd8, 0xff, ..] => "image/jpeg",
        b if b.starts_with(b"\x89PNG\r\n\x1a\n") => "image/png",
        b if b.starts_with(b"GIF87a") || b.starts_with(b"GIF89a") => "image/gif",
        b if b.starts_with(b"RIFF") && b.get(8..12) == Some(b"WEBP") => "image/webp",
        _ => return Err(FAILED),
    };
    Ok((
        [
            (header::CONTENT_TYPE, mime),
            (header::X_CONTENT_TYPE_OPTIONS, "nosniff"),
        ],
        bytes,
    )
        .into_response())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[tokio::test]
    async fn image_type_comes_from_bytes() {
        let response = |data: &'static [u8]| {
            axum::http::Response::builder()
                .header(header::CONTENT_TYPE, "image/png")
                .body(data)
                .unwrap()
                .into()
        };
        assert_eq!(image(response(b"<html>")).await.unwrap_err(), FAILED);
        let gif = image(response(b"GIF89a...")).await.unwrap();
        assert_eq!(gif.headers()[header::CONTENT_TYPE], "image/gif");
        let oversized = axum::http::Response::new(vec![0; LIMIT + 1]);
        assert_eq!(image(oversized.into()).await.unwrap_err(), FAILED);
    }

    #[test]
    fn restrict_addresses() {
        for ip in [
            "127.0.0.1",
            "10.0.0.1",
            "172.16.1.5",
            "192.168.0.2",
            "169.254.169.254",
            "100.64.1.2",
            "::1",
            "::ffff:127.0.0.1",
            "fd00::1",
            "fe80::1",
            "64:ff9b::7f00:1",
            "2002:7f00:1::",
        ] {
            assert!(!public(ip.parse().unwrap()), "{ip}");
        }
        for ip in ["1.1.1.1", "2606:4700:4700::1111"] {
            assert!(public(ip.parse().unwrap()));
        }
    }
}
