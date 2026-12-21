//! Visible mail rows share decoded icons. Only registrable domains leave the device.
use crate::{cache, mime, network::Api, remote_images, state::State};
use lru::LruCache;
use rune::{Color, Image, SurfaceFit};
use std::{
    cell::{OnceCell, RefCell},
    collections::HashSet,
    num::NonZeroUsize,
    sync::Arc,
    time::Duration,
};

#[cfg(test)]
mod tests;

const DAY: i64 = 86_400;
const MAX_BYTES: usize = 64 * 1024;
const MAX_DOWNLOADS: usize = 6;

fn domain(header: &str) -> Option<Arc<str>> {
    if header.len() > 8192 {
        return None;
    }
    let addresses = mime::addresses(header);
    let (local, host) = addresses.first()?.rsplit_once('@')?;
    if local.is_empty() || host.contains('%') {
        return None;
    }
    let url::Host::Domain(host) = url::Host::parse(host).ok()? else {
        return None;
    };
    let host = host.strip_suffix('.').unwrap_or(&host);
    if host.len() > 253
        || host.split('.').any(|label| {
            label.is_empty()
                || label.len() > 63
                || label.starts_with('-')
                || label.ends_with('-')
                || !label
                    .bytes()
                    .all(|c| c.is_ascii_alphanumeric() || c == b'-')
        })
    {
        return None;
    }
    let site = psl::domain(host.as_bytes())?;
    if !site.suffix().is_known() {
        return None;
    }
    Some(std::str::from_utf8(site.as_bytes()).ok()?.into())
}

struct Entry {
    expires: i64,
    image: Option<Image>,
    tone: OnceCell<IconTone>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum IconTone {
    Dark,
    Light,
    Other,
}

impl Entry {
    fn ready(&self) -> Option<(Image, IconTone)> {
        let image = self.image.as_ref()?;
        if !image.is_ready() || image.error().is_some() {
            return None;
        }
        let tone = self.tone.get_or_init(|| {
            image
                .with_mip(0, |_, _, pixels| icon_tone(pixels))
                .unwrap_or(IconTone::Other)
        });
        Some((image.clone(), *tone))
    }
}

// Rune stores sRGB-encoded, premultiplied pixels. Compare linear luminance
// against alpha so translucent edges do not turn a white mark into a dark one.
fn icon_tone(pixels: &[u8]) -> IconTone {
    let mut coverage = 0.;
    let mut dark = 0.;
    let mut light = 0.;
    for &[r, g, b, a] in pixels.as_chunks::<4>().0 {
        if a == 0 {
            continue;
        }
        let alpha = f32::from(a) / 255.;
        let luminance = Color::srgb_u8(r, g, b).luminance();
        coverage += alpha;
        if luminance < 0.12 * alpha {
            dark += alpha;
        } else if luminance > 0.6 * alpha {
            light += alpha;
        }
    }
    // Ignore opaque tiles and small cutouts such as antialiased corners.
    if coverage >= (pixels.len() / 4) as f32 * 0.94 {
        IconTone::Other
    } else if dark > coverage * 0.6 {
        IconTone::Dark
    } else if light > coverage * 0.6 {
        IconTone::Light
    } else {
        IconTone::Other
    }
}

pub struct Favicons {
    domains: RefCell<LruCache<String, Option<Arc<str>>>>,
    entries: RefCell<LruCache<Arc<str>, Entry>>,
    reading: RefCell<HashSet<Arc<str>>>,
    fetching: RefCell<HashSet<Arc<str>>>,
    decoding: Vec<Image>,
    api: OnceCell<Api>,
}

impl Default for Favicons {
    fn default() -> Self {
        Self {
            domains: RefCell::new(LruCache::new(NonZeroUsize::new(1024).unwrap())),
            entries: RefCell::new(LruCache::new(NonZeroUsize::new(512).unwrap())),
            reading: RefCell::default(),
            fetching: RefCell::default(),
            decoding: vec![],
            api: OnceCell::new(),
        }
    }
}

impl Favicons {
    fn site(&self, header: &str) -> Option<Arc<str>> {
        let mut domains = self.domains.borrow_mut();
        if let Some(value) = domains.get(header) {
            return value.clone();
        }
        let value = domain(header);
        if header.len() <= 8192 {
            domains.put(header.to_owned(), value.clone());
        }
        value
    }

    pub fn poll(&mut self) -> bool {
        let count = self.decoding.len();
        self.decoding.retain(|image| !image.is_ready());
        count != self.decoding.len()
    }

    #[cfg(not(target_arch = "wasm32"))]
    pub fn settled(&self) -> bool {
        self.decoding.is_empty()
            && self.reading.borrow().is_empty()
            && self.fetching.borrow().is_empty()
    }
}

impl State {
    pub(crate) fn cache_favicon(&mut self, site: Arc<str>, expires: i64, data: Vec<u8>) {
        let image = self
            .images
            .as_ref()
            .filter(|_| !data.is_empty() && data.len() <= MAX_BYTES)
            .map(|images| images.load_resized(data, [18., 18.], 3., SurfaceFit::Fit));
        if let Some(image) = &image
            && !image.is_ready()
        {
            self.favicons.decoding.push(image.clone());
        }
        self.favicons.entries.get_mut().put(
            site,
            Entry {
                expires,
                image,
                tone: OnceCell::new(),
            },
        );
    }

    // Rune builds only the visible virtual rows. Don't scan or fetch the rest of the mailbox.
    pub(crate) fn favicon(&self, header: &str) -> Option<(Image, IconTone)> {
        self.images.as_ref()?;
        let icons = &self.favicons;
        let site = icons.site(header)?;
        let mut entries = icons.entries.borrow_mut();
        let entry = entries.get(&site);
        let image = entry.and_then(Entry::ready);
        if self.sample()
            || self.net.loading
            || self.device.account.is_empty()
            || entry
                .as_ref()
                .is_some_and(|e| e.expires > chrono::Utc::now().timestamp())
        {
            return image;
        }

        // Read disk hits independently so a slow network cannot block them.
        let persistent = self.device.persistent;
        if persistent && entry.is_none() {
            if icons.reading.borrow_mut().insert(site.clone()) {
                self.background(
                    async move { (cache::icon(&site).await, site) },
                    |s, (saved, site), _| {
                        s.favicons.reading.get_mut().remove(&site);
                        let (expires, data) = saved.unwrap_or_default();
                        s.cache_favicon(site, expires, data);
                    },
                );
            }
            return None;
        }
        let mut fetching = icons.fetching.borrow_mut();
        if fetching.len() < MAX_DOWNLOADS && fetching.insert(site.clone()) {
            let api = icons.api.get_or_init(|| self.api()).clone();
            let stale = entry.is_some_and(|e| e.image.is_some());
            self.background(
                async move { (download(api, &site, persistent, stale).await, site) },
                |s, (result, site), _| {
                    s.favicons.fetching.get_mut().remove(&site);
                    if let Some((expires, data)) = result {
                        s.cache_favicon(site, expires, data);
                    } else {
                        // Keep a stale icon when offline. Retry transient errors on the next visit.
                        let retry = chrono::Utc::now().timestamp() + 900;
                        if let Some(entry) = s.favicons.entries.get_mut().get_mut(&site) {
                            entry.expires = retry;
                        } else {
                            s.cache_favicon(site, retry, vec![]);
                        }
                    }
                },
            );
        }
        image
    }
}

async fn download(api: Api, site: &str, persistent: bool, stale: bool) -> Option<(i64, Vec<u8>)> {
    let url = format!("https://www.google.com/s2/favicons?domain={site}&sz=64");
    let response = api
        .external_image(&url)
        .timeout(Duration::from_secs(10))
        .send()
        .await
        .ok()?;
    let (age, data) = match response.status().as_u16() {
        200 => (
            90 * DAY,
            remote_images::raster(response, MAX_BYTES).await?.1,
        ),
        // The image proxy returns 502 when the provider has no matching icon.
        404 | 502 if !stale => (DAY, Vec::new()),
        _ => return None,
    };
    let expires = chrono::Utc::now().timestamp() + age;
    if persistent {
        cache::save_icon(site, expires, &data).await;
    }
    Some((expires, data))
}
