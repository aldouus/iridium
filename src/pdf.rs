use crate::{State, mail::File, state::Panel};
use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD as B64};
use reader_rune_view::{
    Fit, PdfView,
    reader_core::{CancelToken, Document, ErrorKind, PixelRect, RenderRequest},
};
use rune::{
    Decay, GesturePhase, Pixels, RecognizerOutput, SecretInput, SecretString, Tx, VelocityTracker,
};
use std::{cell::RefCell, sync::Arc, time::Duration};

#[derive(Clone, Copy, Debug, PartialEq)]
pub(crate) enum PdfError {
    PasswordRequired,
    IncorrectPassword,
    Invalid,
}

struct Thumbnail {
    file: File,
    pixels: Option<Pixels>,
    pending: bool,
    visible: bool,
}

struct Glide {
    start: f64,
    origin: [f32; 2],
    velocity: [f32; 2],
}

impl Glide {
    // Sample from release so display scale and frame rate don't accumulate rounding errors.
    fn advance(&self, pdf: &mut PdfView, tx: &mut Tx) -> bool {
        let dt = tx.clock() - self.start;
        let from = pdf.scroll();
        let step = [0, 1].map(|i| {
            let (pos, speed) =
                Decay::IOS_NORMAL.sample_from(self.origin[i] as f64, self.velocity[i] as f64, dt);
            (pos as f32 - from[i], speed)
        });
        pdf.scroll_by(step[0].0, step[1].0);
        let to = pdf.scroll();
        (0..2).any(|i| step[i].1.abs() > 5. && (from[i] != to[i] || step[i].0.abs() < 1.))
    }
}

#[derive(Default)]
pub(crate) struct PdfPreview {
    // Create the renderer and its worker pool only on the first successful open.
    viewer: Option<Box<PdfView>>,
    drag: Option<Box<VelocityTracker<[f32; 2]>>>,
    glide: Option<Glide>,
    pub error: Option<PdfError>,
    pub password: SecretInput,
    loading: bool,
    request: u64,
    thumbnails: RefCell<Vec<Thumbnail>>,
}

impl PdfPreview {
    pub fn fetching(&self, file: &File) -> bool {
        self.thumbnails
            .borrow()
            .iter()
            .any(|t| t.pending && t.file.same_part(file))
    }

    pub fn finish_frame(&self) {
        self.thumbnails
            .borrow_mut()
            .retain_mut(|t| std::mem::take(&mut t.visible));
    }

    pub fn active(&self) -> Option<&PdfView> {
        self.viewer
            .as_deref()
            .filter(|pdf| pdf.document().is_some())
    }

    pub fn viewer(&self) -> &PdfView {
        self.viewer.as_deref().expect("The PDF viewer is mounted.")
    }

    pub fn viewer_mut(&mut self) -> &mut PdfView {
        self.viewer
            .as_deref_mut()
            .expect("The PDF viewer is mounted.")
    }

    pub fn stop_scroll(&mut self) {
        self.drag = None;
        self.glide = None;
    }

    pub fn gesture(&mut self, event: RecognizerOutput, tx: &mut Tx) {
        match event {
            RecognizerOutput::Pan {
                phase,
                dx,
                dy,
                time,
                cancelled,
                ..
            } => {
                if phase == GesturePhase::Began {
                    self.viewer_mut().clear_selection();
                    self.drag = Some(Box::default());
                } else if phase == GesturePhase::Moved {
                    self.viewer_mut().scroll_by(-dx, -dy);
                }
                let origin = self.viewer().scroll();
                if let Some(drag) = &mut self.drag {
                    drag.add(time, origin);
                }
                if phase == GesturePhase::Ended
                    && let Some(drag) = self.drag.take()
                    && !cancelled
                {
                    let velocity = drag.velocity();
                    if velocity[0].hypot(velocity[1]) > 50. {
                        self.glide = Some(Glide {
                            start: tx.clock(),
                            origin,
                            velocity,
                        });
                        tx.wake_after(Duration::ZERO);
                    }
                }
            }
            RecognizerOutput::Pinch {
                phase: GesturePhase::Moved,
                delta,
                mid,
                ..
            } => {
                self.stop_scroll();
                let pdf = self.viewer_mut();
                pdf.set_zoom_at(pdf.zoom() * (1. + delta), Some([mid.0, mid.1]));
            }
            _ => {}
        }
    }

    pub fn poll(&mut self, tx: &mut Tx) -> bool {
        let Some(pdf) = self
            .viewer
            .as_deref_mut()
            .filter(|pdf| pdf.document().is_some())
        else {
            return false;
        };
        let mut changed = pdf.poll(tx);
        if let Some(glide) = &self.glide {
            let before = pdf.scroll();
            if glide.advance(pdf, tx) {
                tx.wake_after(Duration::ZERO);
            } else {
                self.glide = None;
            }
            changed |= before != pdf.scroll();
        }
        changed
    }

    #[cfg(not(target_arch = "wasm32"))]
    pub fn settled(&self) -> bool {
        !self.loading
            && !self.thumbnails.borrow().iter().any(|t| t.pending)
            && self.active().is_none_or(|pdf| {
                let stats = pdf.renderer().stats();
                !pdf.tiles().is_empty() && stats.in_flight == 0 && stats.queued == 0
            })
    }
}

impl State {
    // Only visible attachments request thumbnails. Leave large Gmail files
    // on the server until opened, and bound the work per conversation.
    pub fn pdf_thumbnail(&self, file: &File) -> Option<Pixels> {
        let mut thumbs = self.pdf.thumbnails.borrow_mut();
        if let Some(thumb) = thumbs.iter_mut().find(|t| t.file.same_part(file)) {
            thumb.visible = true;
            return thumb.pixels.clone();
        }
        let remote = file.data.is_empty();
        if self.panel == Panel::Attachment
            || thumbs.iter().filter(|t| t.pending).count() >= 2
            || (remote
                && (self.sample()
                    || self.net.loading
                    || file.attachment.is_empty()
                    || file.size == 0
                    || file.size > 4 * 1024 * 1024))
        {
            return None;
        }
        thumbs.push(Thumbnail {
            file: file.clone(),
            pixels: None,
            pending: true,
            visible: true,
        });
        let mut file = file.clone();
        let api = remote.then(|| self.api());
        self.background(
            async move {
                if let Some(mut api) = api {
                    let _ = api.download(&mut file).await;
                }
                let bitmap = decode(&file.data, None).ok().and_then(|doc| {
                    let size = doc.page_size(0).ok()?;
                    if !size.w.is_finite() || size.w <= 0. {
                        return None;
                    }
                    let scale = (308. / size.w).min(16.);
                    let request =
                        RenderRequest::page(0, scale).region(PixelRect::new(0, 0, 308, 144));
                    doc.render(&request, &CancelToken::new()).ok()
                });
                (file, bitmap)
            },
            move |s, (file, bitmap), _| {
                if let Some(thumb) = s
                    .pdf
                    .thumbnails
                    .get_mut()
                    .iter_mut()
                    .find(|t| t.file.same_part(&file))
                {
                    thumb.pending = false;
                    thumb.pixels = bitmap.map(|b| Pixels::from_rgba(b.width, b.height, b.data));
                }
                if remote {
                    s.attachment_loaded(file);
                }
            },
        );
        None
    }

    pub fn close_preview(&mut self) {
        self.preview = None;
        self.pdf.stop_scroll();
        self.pdf.request = self.pdf.request.wrapping_add(1);
        self.pdf.loading = false;
        self.pdf.error = None;
        self.pdf.password.clear_and_hide();
        if let Some(pdf) = self.pdf.viewer.as_deref_mut()
            && pdf.document().is_some()
        {
            pdf.clear();
        }
    }

    pub fn preview_file(&mut self, file: File) {
        if file.is_pdf() {
            self.load_pdf(file.data.clone(), None);
        }
        self.preview = Some(file);
    }

    pub fn unlock_pdf(&mut self) {
        if let Some(file) = &self.preview
            && matches!(
                self.pdf.error,
                Some(PdfError::PasswordRequired | PdfError::IncorrectPassword)
            )
            && !self.pdf.password.is_empty()
        {
            let password = self.pdf.password.take_secret();
            self.load_pdf(file.data.clone(), Some(password));
        }
    }

    fn load_pdf(&mut self, data: Arc<str>, password: Option<SecretString>) {
        self.pdf.error = None;
        let request = self.pdf.request;
        self.pdf.loading = true;
        self.background(
            async move {
                let doc = decode(&data, password)?;
                // Resolve page sizes before the UI lays out the pages.
                doc.page_sizes();
                Ok(doc)
            },
            move |s, result: Result<Document, PdfError>, tx| {
                if s.panel != Panel::Attachment || request != s.pdf.request {
                    return;
                }
                s.pdf.loading = false;
                match result {
                    Ok(document) => {
                        let wake = s.waker();
                        let pdf = s.pdf.viewer.get_or_insert_with(|| {
                            let mut pdf = Box::new(PdfView::with_budget(32 << 20));
                            pdf.setup(wake);
                            pdf
                        });
                        pdf.set_fit(Fit::Page);
                        pdf.set_document(document);
                        tx.focus_when_shown("preview-pdf-viewport", false);
                    }
                    Err(error) => {
                        s.pdf.error = Some(error);
                        if error != PdfError::Invalid {
                            tx.focus_when_shown("pdf-password", false);
                        }
                    }
                }
            },
        );
    }
}

fn decode(data: &str, password: Option<SecretString>) -> Result<Document, PdfError> {
    #[cfg(target_arch = "wasm32")]
    {
        use reader_rune_view::reader_core;
        // Darkline's web build expects its host to supply the standard fonts
        // and CMaps. Include them in the offline bundle and install them once.
        static ASSETS: std::sync::LazyLock<bool> = std::sync::LazyLock::new(|| {
            reader_core::install_web_standard_fonts(include_bytes!("../web/pdf/standard-fonts.bin"))
                && reader_core::install_web_cmaps(include_bytes!("../web/pdf/cmaps.brotli"))
        });
        if !*ASSETS {
            return Err(PdfError::Invalid);
        }
    }
    let bytes = B64
        .decode(data.trim_end_matches('='))
        .map_err(|_| PdfError::Invalid)?;
    let doc = match &password {
        Some(secret) => secret.expose_secret(|p| Document::from_bytes(bytes, Some(p))),
        None => Document::from_bytes(bytes, None),
    }
    .map_err(|err| match err.kind {
        ErrorKind::Encrypted if password.is_some() => PdfError::IncorrectPassword,
        ErrorKind::Encrypted => PdfError::PasswordRequired,
        _ => PdfError::Invalid,
    })?;
    if doc.page_count() == 0 {
        return Err(PdfError::Invalid);
    }
    Ok(doc)
}
