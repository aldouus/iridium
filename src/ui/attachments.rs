use super::*;
use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD as B64};
use rune::{Image, Spring, SurfaceFit};
use std::{cell::RefCell, sync::Arc};

mod pdf;

const WIDTH: f32 = 154.;
const HEIGHT: f32 = 103.;
const RADIUS: f32 = 4.;

// Retain only the images on the current page. Rune caches decoded pixels,
// but asking for them by bytes would still decode base64 on every keystroke.
#[derive(Clone, Copy, PartialEq)]
enum Size {
    Tile,
    Preview,
    Avatar,
}

struct CachedImage {
    data: Arc<str>,
    size: Size,
    image: Image,
    visible: bool,
    pending: bool,
}

#[derive(Default)]
pub(crate) struct AttachmentImages(RefCell<Vec<CachedImage>>);

impl AttachmentImages {
    fn get(&self, file: &File, images: &rune::ImageCache, size: Size) -> Option<Image> {
        let mut entries = self.0.borrow_mut();
        if let Some(entry) = entries
            .iter_mut()
            .find(|e| e.size == size && Arc::ptr_eq(&file.data, &e.data))
        {
            entry.visible = true;
            entry.pending = !entry.image.is_ready();
            return Some(entry.image.clone());
        }
        let bytes = B64.decode(file.data.as_bytes()).ok()?;
        let image = match size {
            Size::Tile => images.load_resized(bytes, [WIDTH, HEIGHT], 2., tile_fit(file)),
            Size::Preview => images.load_scaled(bytes, 1024., 2.),
            Size::Avatar => images.load_resized(bytes, [32., 32.], 3., SurfaceFit::Fill),
        };
        entries.push(CachedImage {
            data: file.data.clone(),
            size,
            pending: !image.is_ready(),
            image: image.clone(),
            visible: true,
        });
        Some(image)
    }

    pub fn needs_redraw(&self) -> bool {
        self.0
            .borrow()
            .iter()
            .any(|e| e.pending && e.image.is_ready())
    }

    pub(super) fn avatar(&self, file: &File, images: &rune::ImageCache) -> Option<Image> {
        self.get(file, images, Size::Avatar)
            .filter(|image| image.is_ready() && image.error().is_none())
    }

    pub(super) fn cover(&self, file: &File, images: &rune::ImageCache) -> Option<Image> {
        self.get(file, images, Size::Preview)
            .filter(|image| image.is_ready() && image.error().is_none())
    }

    #[cfg(any(test, not(target_arch = "wasm32")))]
    pub fn settled(&self) -> bool {
        self.0.borrow().iter().all(|e| !e.pending)
    }

    pub(super) fn finish_frame(&self) {
        self.0
            .borrow_mut()
            .retain_mut(|entry| std::mem::take(&mut entry.visible));
    }
}

pub(super) fn inline(
    s: &State,
    l: Layout,
    file: &File,
    width: f32,
    key: String,
    href: Option<&str>,
) -> El {
    let image = s
        .images
        .as_ref()
        .and_then(|cache| s.attachment_images.get(file, cache, Size::Preview));
    let face = if let Some(image) = image
        && let Some([w, h]) = image.size()
        && w > 0
        && h > 0
    {
        let scale = (width / w as f32).min(1.);
        el().size(w as f32 * scale, h as f32 * scale)
            .pixels_fit(image.pixels(), SurfaceFit::Fit)
    } else {
        let name = if file.data.is_empty() {
            format!("Load image · {}", file.name)
        } else {
            file.name.clone()
        };
        line(name, 13., REGULAR, l.p.muted).max_w(width).h(28.)
    };
    if let Some(url) = href.filter(|url| crate::mime::web_url(url) && !file.data.is_empty()) {
        let url = url.to_owned();
        return face
            .key(key)
            .role("link")
            .label(&url)
            .help(url.clone())
            .on_press(move |s: &mut State, tx: &mut Tx| {
                if tx.open_url(&url).is_err() {
                    s.toast("Iridium could not open the link.");
                }
            });
    }
    let file = file.clone();
    face.key(key)
        .role("button")
        .label(&file.name)
        .on_press(move |s: &mut State, tx: &mut Tx| s.open_attachment(file.clone(), tx))
}

pub(super) fn tiles<'a>(
    s: &State,
    l: Layout,
    files: impl IntoIterator<Item = &'a File>,
    message: Option<usize>,
) -> El {
    let origin = message.map_or_else(|| "draft".into(), |n| format!("message-{n}"));
    let mut grid = row()
        .key(format!("attachments-{origin}"))
        .mx(-4.)
        .flex_wrap()
        .gap(8.);
    for (i, file) in files.into_iter().enumerate() {
        let id = format!("file-{origin}-{i}");
        let mut tile = el()
            .key(format!("tile-{origin}-{i}"))
            .size(WIDTH, HEIGHT)
            .hover_group()
            .group_motion(Spring::NONE, Spring::NONE)
            .hover_motion(Spring::NONE, Spring::NONE)
            .child(
                face(s, l, file, &id)
                    .key(&id)
                    .size(WIDTH, HEIGHT)
                    .radius(RADIUS)
                    .role("button")
                    .focusable(true)
                    .label(file.name.clone())
                    .help(file.name.clone())
                    .hover_brightness(0.95)
                    .press_brightness(0.90)
                    .hover_motion(Spring::NONE, Spring::NONE)
                    .press_motion(Spring::NONE, Spring::NONE)
                    .on_press({
                        let file = file.clone();
                        move |s: &mut State, tx: &mut Tx| s.open_attachment(file.clone(), tx)
                    }),
            );
        let target = if l.touch { 44. } else { 32. };
        let size = if l.touch { 28. } else { 22. };
        let action = |key: String, name: &str, glyph: &'static Icon, right: f32| {
            let control = el()
                .key(key)
                .role("button")
                .focusable(true)
                .label(format!("{name} {}", file.name))
                .help(name)
                .absolute(WIDTH - target - right, HEIGHT - target)
                .size(target, target)
                .center()
                .child(
                    el().size(size, size)
                        .radius(size / 2.)
                        .center()
                        .fill(l.p.bg)
                        .shadow(1., 4., gray(0).alpha(0.16))
                        .child(icon(glyph, 14.).color(l.p.ink)),
                );
            if l.touch {
                control
            } else {
                control.group_opacity(0., 1.)
            }
        };
        let download = message.is_some() || !l.touch;
        if download {
            let file = file.clone();
            tile = tile.child(
                action(format!("download-{id}"), "Download", &DOWNLOAD, 0.)
                    .on_press(move |s: &mut State, tx: &mut Tx| s.download(file.clone(), tx)),
            );
        }
        if message.is_none() {
            let right = if download { target } else { 0. };
            tile = tile.child(
                action(format!("remove-file-{i}"), "Remove", &CLOSE, right).on_press(
                    move |s: &mut State| {
                        if i < s.editor.source.files.len() {
                            s.editor.source.files.remove(i);
                            s.dirty();
                        }
                    },
                ),
            );
        }
        grid = grid.child(tile);
    }
    grid
}

fn tile_fit(file: &File) -> SurfaceFit {
    if file.mime == "image/svg+xml" {
        SurfaceFit::Fit
    } else {
        SurfaceFit::Fill
    }
}

fn face(s: &State, l: Layout, file: &File, id: &str) -> El {
    if file.mime.starts_with("image/")
        && !file.data.is_empty()
        && let Some(images) = &s.images
        && let Some(image) = s.attachment_images.get(file, images, Size::Tile)
        && image.is_ready()
        && image.error().is_none()
    {
        return el().fill(l.p.selected).clip_rounded(RADIUS).child(
            el().w_full()
                .h_full()
                .pixels_fit(image.pixels(), tile_fit(file)),
        );
    }
    let (name, ext) = parts(file);
    let dark = l.p.dark;
    let (paper, ink) = if dark {
        (Color::srgb_u8(58, 57, 55), l.p.ink)
    } else {
        (Color::srgb_u8(242, 240, 236), Color::srgb_u8(72, 72, 70))
    };
    if file.is_pdf()
        && let Some(pixels) = s.pdf_thumbnail(file)
    {
        return col()
            .fill(paper)
            .clip_rounded(RADIUS)
            .child(
                el().key(format!("pdf-thumbnail-{id}"))
                    .w_full()
                    .h(72.)
                    .fill(gray(255))
                    .pixels_fit(&pixels, SurfaceFit::Fit),
            )
            .child(
                row()
                    .grow(1.)
                    .center_y()
                    .px(7.)
                    .pr(if l.touch { 39. } else { 7. })
                    .gap(6.)
                    .child(label("PDF", 11., REGULAR, extension_color("PDF", dark)))
                    .child(line(name, 12., REGULAR, ink)),
            );
    }
    col()
        .fill(paper)
        .px(8.)
        .py(8.)
        .items_start()
        .child(
            text(name.to_owned())
                .font(ui_font(12., REGULAR).lh(16.))
                .color(ink)
                .w_full()
                .wrap_anywhere()
                .max_lines(3),
        )
        .child(spacer())
        .child(
            row()
                .center()
                .h(19.)
                .px(6.)
                .radius(2.)
                .fill(l.p.bg)
                .child(label(&ext, 12., REGULAR, extension_color(&ext, dark))),
        )
}

fn parts(file: &File) -> (&str, String) {
    if let Some((name, ext)) = file.name.rsplit_once('.')
        && !name.is_empty()
        && (1..=10).contains(&ext.len())
        && ext.bytes().all(|b| b.is_ascii_alphanumeric())
    {
        return (name, ext.to_ascii_uppercase());
    }
    let kind = match file.mime.as_str() {
        _ if file.is_pdf() => "PDF",
        "text/plain" => "TXT",
        "text/csv" => "CSV",
        "image/jpeg" => "JPG",
        "image/png" => "PNG",
        "image/gif" => "GIF",
        "image/webp" => "WEBP",
        "application/zip" => "ZIP",
        _ => "FILE",
    };
    (&file.name, kind.into())
}

fn extension_color(ext: &str, dark: bool) -> Color {
    let [r, g, b] = match ext {
        "CSV" | "XLS" | "XLSX" | "NUMBERS" | "ODS" => [143, 205, 139],
        "PDF" => [226, 90, 81],
        "DOC" | "DOCX" | "RTF" | "PAGES" | "ODT" => [74, 138, 214],
        "PPT" | "PPTX" | "KEY" | "ODP" => [228, 142, 62],
        "ZIP" | "TAR" | "GZ" | "RAR" | "7Z" => [150, 112, 193],
        _ => return if dark { gray(184) } else { gray(108) },
    };
    Color::srgb_u8(r, g, b)
}

fn preview_content(s: &State, file: &File, p: Palette) -> El {
    let loading = || label("Loading image…", 14., REGULAR, p.muted).key("preview-loading");
    let failed = || {
        label(
            "Iridium could not preview this image.",
            14.,
            REGULAR,
            p.muted,
        )
        .key("preview-error")
    };
    if file.data.is_empty() {
        return if file.attachment.is_empty() {
            failed()
        } else {
            loading()
        };
    }
    let Some(images) = &s.images else {
        return failed();
    };
    let Some(image) = s.attachment_images.get(file, images, Size::Preview) else {
        return failed();
    };
    if image.error().is_some() {
        return failed();
    }
    let (key, image) = if image.is_ready() {
        ("preview-full", image)
    } else if let Some(thumb) = s.attachment_images.get(file, images, Size::Tile)
        && thumb.size().is_some()
    {
        ("preview-thumbnail", thumb)
    } else {
        return loading();
    };
    el().key(key)
        .w_full()
        .h_full()
        .pixels_fit(image.pixels(), SurfaceFit::Fit)
}

pub(super) fn preview(s: &State, l: Layout) -> El {
    let Some(file) = &s.preview else { return el() };
    let p = Palette::new(true);
    let header = row()
        .w_full()
        .h(56.)
        .px(14.)
        .gap(10.)
        .center_y()
        .child(
            button("preview-close", "Close preview", p)
                .size(36., 36.)
                .child(icon(&CLOSE, 19.).color(p.ink))
                .on_press(|s: &mut State| s.back()),
        )
        .child(line(&file.name, 14., REGULAR, p.ink).w(0.).grow(1.));
    let download = button("preview-download", "Download attachment", p)
        .h(36.)
        .px(12.)
        .child(label("Download", 13., REGULAR, p.ink))
        .on_press(|s: &mut State, tx: &mut Tx| {
            if let Some(file) = &s.preview {
                s.download(file.clone(), tx);
            }
        });
    let controls = s.pdf.active().map(|view| pdf::controls(view, l, p));
    let (header, footer) = match controls {
        Some(controls) if !l.phone => (
            header
                .child(controls)
                .child(row().w(0.).grow(1.).child(spacer()).child(download)),
            None,
        ),
        controls => (header.child(download), controls),
    };
    let mut panel = col()
        .key("dialog-Attachment")
        .role("dialog")
        .label(file.name.clone())
        .absolute(0., 0.)
        .size(l.w, l.h)
        .fill(gray(20))
        .modal_tx(true, |s: &mut State, _| s.back())
        .child(header);
    if file.is_pdf() {
        panel = panel.child(pdf::content(s, p));
        if let Some(controls) = footer {
            panel = panel.child(row().w_full().h(54.).center().child(controls));
        }
        panel
    } else {
        panel.child(
            el().key("preview-image")
                .w_full()
                .grow(1.)
                .min_h(0.)
                .center()
                .px(16.)
                .py(16.)
                .child(preview_content(s, file, p)),
        )
    }
}
