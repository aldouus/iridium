use crate::{mail::File, network::Api, state::State};
use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD as B64};
use futures::{
    StreamExt,
    future::{AbortHandle, abortable},
};
use std::{
    cell::{OnceCell, RefCell},
    collections::HashMap,
};

const MAX_DOWNLOADS: usize = 4;
const AUTO_LOAD_BUDGET: u64 = 64 * 1024 * 1024;

#[cfg(all(test, not(target_arch = "wasm32")))]
mod tests;

pub(crate) enum RemoteImage<'a> {
    Ready(&'a File),
    Loading,
    Manual,
}

#[derive(Default)]
pub(crate) struct MessageImages {
    // A failed URL stays manual for this conversation. Redraws must not retry it.
    results: HashMap<String, Option<File>>,
    pending: RefCell<HashMap<String, AbortHandle>>,
    bytes: u64,
    api: OnceCell<Api>,
}

impl MessageImages {
    pub fn clear(&mut self) {
        for (_, request) in self.pending.get_mut().drain() {
            request.abort();
        }
        self.results.clear();
        self.bytes = 0;
    }
}

impl Drop for MessageImages {
    fn drop(&mut self) {
        self.clear();
    }
}

async fn fetch(request: reqwest::RequestBuilder) -> Option<File> {
    let response = request
        .timeout(std::time::Duration::from_secs(15))
        .send()
        .await
        .ok()?;
    let (mime, data) = raster(response, 8 * 1024 * 1024).await?;
    Some(File {
        name: format!("image.{}", &mime[6..]),
        mime,
        size: data.len() as u64,
        data: B64.encode(data).into(),
        ..File::default()
    })
}

pub(crate) async fn raster(response: reqwest::Response, limit: usize) -> Option<(String, Vec<u8>)> {
    if !response.status().is_success()
        || response.content_length().is_some_and(|n| n > limit as u64)
    {
        return None;
    }
    let mime = response
        .headers()
        .get("content-type")?
        .to_str()
        .ok()?
        .split(';')
        .next()?
        .trim()
        .to_ascii_lowercase();
    if !matches!(
        mime.as_str(),
        "image/png" | "image/jpeg" | "image/gif" | "image/webp"
    ) {
        return None;
    }
    let mut stream = response.bytes_stream();
    let mut data = Vec::new();
    while let Some(chunk) = stream.next().await {
        let bytes = chunk.ok()?;
        if bytes.len() + data.len() > limit {
            return None;
        }
        data.extend_from_slice(&bytes);
    }
    (!data.is_empty()).then_some((mime, data))
}

pub struct AccountPhoto {
    pub url: String,
    pub file: Option<File>,
}

impl State {
    pub fn load_account_photo(&mut self) {
        let Some(url) = self
            .current_account()
            .map(|account| account.picture.trim())
            .filter(|url| !self.sample() && url.starts_with("https://"))
        else {
            self.account_photo = None;
            return;
        };
        // Keep the photo and any pending download separate from the open message.
        if self
            .account_photo
            .as_ref()
            .is_some_and(|photo| photo.url == url)
        {
            return;
        }
        let request = self.api().external_image(url);
        let url = url.to_owned();
        self.account_photo = Some(AccountPhoto {
            url: url.clone(),
            file: None,
        });
        self.background(fetch(request), move |s, result, _| {
            if s.account_photo
                .as_ref()
                .is_some_and(|photo| photo.url == url)
            {
                // A failed request can retry the next time the drawer opens.
                s.account_photo = result.map(|file| AccountPhoto {
                    url,
                    file: Some(file),
                });
            }
        });
    }

    // Only the reader requests an image. Collapsed messages and hidden quotes
    // never reach this path. Each completed request wakes the next render.
    pub(crate) fn message_image(&self, url: &str) -> RemoteImage<'_> {
        let images = &self.remote_images;
        if images.pending.borrow().contains_key(url) {
            return RemoteImage::Loading;
        }
        if let Some(result) = images.results.get(url) {
            return result
                .as_ref()
                .map_or(RemoteImage::Manual, RemoteImage::Ready);
        }
        if self.device.block_external_images || self.sample() || images.bytes >= AUTO_LOAD_BUDGET {
            return RemoteImage::Manual;
        }
        if images.pending.borrow().len() < MAX_DOWNLOADS {
            self.request_image(url, false);
        }
        RemoteImage::Loading
    }

    pub(crate) fn load_external_image(&self, url: &str) {
        self.request_image(url, true);
    }

    fn request_image(&self, url: &str, manual: bool) {
        let images = &self.remote_images;
        if images.pending.borrow().contains_key(url)
            || images.results.get(url).is_some_and(Option::is_some)
        {
            return;
        }
        // Use the authenticated proxy on every platform. Sender-provided URLs
        // must never cause direct requests to the device's private network.
        let request = images.api.get_or_init(|| self.api()).external_image(url);
        let (task, cancel) = abortable(fetch(request));
        let url = url.to_owned();
        images
            .pending
            .borrow_mut()
            .insert(url.clone(), cancel.clone());
        let thread = self.active.clone();
        self.background(task, move |s, result, _| {
            if cancel.is_aborted() {
                return;
            }
            s.remote_images.pending.get_mut().remove(&url);
            if s.active != thread {
                return;
            }
            let file = result.ok().flatten();
            if let Some(file) = &file {
                s.remote_images.bytes += file.size;
            } else if manual {
                s.toast("Iridium could not load the external image.");
            }
            s.remote_images.results.insert(url, file);
        });
    }
}
