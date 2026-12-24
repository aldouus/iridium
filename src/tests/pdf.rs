use super::*;
use reader_rune_view::{
    Fit,
    reader_core::{CancelToken, RenderRequest},
};
use rune::TouchPhase::{Ended, Moved, Started};
#[cfg(target_arch = "wasm32")]
use wasm_bindgen_test::wasm_bindgen_test as test;

async fn wait_for(rt: &mut Runtime<State>, key: &str) {
    for _ in 0..180 {
        #[cfg(target_arch = "wasm32")]
        wasm_bindgen_futures::JsFuture::from(js_sys::Promise::resolve(
            &wasm_bindgen::JsValue::NULL,
        ))
        .await
        .unwrap();
        #[cfg(not(target_arch = "wasm32"))]
        tokio::time::sleep(std::time::Duration::from_millis(2)).await;
        rt.frame(1. / 60.);
        if rt.find(key).is_some() {
            rt.frame(1. / 60.);
            return;
        }
    }
    panic!("The PDF did not show {key}.");
}

#[test]
fn pdf_attachment_type_accepts_gmail_and_draft_metadata() {
    let mut file = demo::guide();
    file.name = "Report".into();
    file.mime = "Application/PDF; name=Report".into();
    assert!(file.is_pdf());
    file.mime = "application/octet-stream".into();
    file.name = "Report.PdF".into();
    assert!(file.is_pdf());
    file.name = "Report.pdf.txt".into();
    assert!(!file.is_pdf());
    assert!(!demo::logo().is_pdf());
    assert!(!demo::guest_list().is_pdf());
}

#[cfg_attr(not(target_arch = "wasm32"), tokio::test)]
#[cfg_attr(target_arch = "wasm32", test)]
async fn protected_pdf_uses_a_temporary_masked_input() {
    let mut rt = runtime((390., 844.));
    let data = include_bytes!("protected.pdf");
    rt.state.mail.threads[3].messages[0].files = vec![File {
        data: B64.encode(data).into(),
        size: data.len() as u64,
        name: "Private.pdf".into(),
        mime: "application/pdf".into(),
        ..Default::default()
    }];
    click(&mut rt, "row-3");
    click(&mut rt, "file-message-0-0");
    wait_for(&mut rt, "pdf-password").await;
    type_text(&mut rt, "incorrect");
    assert!(!rt.state.pdf.password.is_empty());
    press(&mut rt, Key::Enter);
    wait_for(&mut rt, "pdf-password").await;
    assert_eq!(
        rt.state.pdf.error,
        Some(crate::pdf::PdfError::IncorrectPassword)
    );
    assert!(rt.state.pdf.password.is_empty());
    type_text(&mut rt, "guide");
    assert!(
        !rt.elements()
            .iter()
            .any(|e| e.text.as_deref() == Some("guide"))
    );
    click(&mut rt, "pdf-unlock");
    wait_for(&mut rt, "preview-pdf-viewport").await;
    assert_eq!(rt.state.pdf.viewer().page_count(), 1);
    assert!(rt.state.pdf.password.is_empty());
    click(&mut rt, "preview-close");
    click(&mut rt, "file-message-0-0");
    wait_for(&mut rt, "pdf-password").await;
    type_text(&mut rt, "draft");
    press(&mut rt, Key::Escape);
    assert!(rt.state.pdf.password.is_empty());
    assert!(rt.state.pdf.active().is_none());
}

async fn touch_preview(file: File) -> Runtime<State> {
    let mut rt = runtime((390., 844.));
    rt.set_touch_controls(true);
    rt.state.open(15);
    rt.state.show(Panel::Attachment);
    rt.state.preview_file(file);
    rt.invalidate();
    wait_for(&mut rt, "preview-pdf-viewport").await;
    rt
}

#[cfg_attr(not(target_arch = "wasm32"), tokio::test)]
#[cfg_attr(target_arch = "wasm32", test)]
async fn pdf_touch_swipe_scrolls_over_text() {
    let mut rt = touch_preview(demo::guide()).await;
    let (_, y) = rt.find("preview-pdf-viewport").unwrap();
    // The first paragraph of the two-page sample is near the viewport center.
    let start = y - 10.;
    rt.touch(1, Started, 144., start, 0.);
    for i in 1..=10 {
        rt.touch(1, Moved, 144., start - i as f32 * 20., i as f64 / 60.);
        rt.frame(1. / 60.);
    }
    rt.touch(1, Ended, 144., start - 200., 0.18);
    rt.frame(1. / 60.);
    let pdf = rt.state.pdf.viewer();
    assert!(
        pdf.scroll()[1] > 100.,
        "scroll {:?}, selected {:?}",
        pdf.scroll(),
        pdf.selected_text()
    );
    assert!(pdf.selection().is_none());
    let release = pdf.scroll()[1];
    rt.frame(1. / 60.);
    rt.frame(1. / 60.);
    let coast = rt.state.pdf.viewer().scroll()[1];
    assert!(coast > release, "a flick should continue after release");
    rt.touch(2, Started, 144., start - 200., 1.);
    rt.frame(1. / 60.);
    let stop = rt.state.pdf.viewer().scroll()[1];
    rt.frame(1. / 60.);
    assert_eq!(rt.state.pdf.viewer().scroll()[1], stop);
    rt.touch(2, Moved, 144., start + 150., 1.15);
    rt.touch(2, Ended, 144., start + 150., 1.17);
    rt.frame(1. / 60.);
    assert!(rt.state.pdf.viewer().scroll()[1] < 10.);
    assert!(rt.state.pdf.viewer().selection().is_none());
}

#[cfg_attr(not(target_arch = "wasm32"), tokio::test)]
#[cfg_attr(target_arch = "wasm32", test)]
async fn pdf_text_selection_needs_a_mouse_or_a_long_press() {
    let mut rt = touch_preview(demo::guide()).await;
    let (_, y) = rt.find("preview-pdf-viewport").unwrap();
    let start = y - 10.;
    rt.touch(1, Started, 144., start, 0.);
    rt.frame(0.6);
    rt.touch(1, Moved, 144., start - 200., 0.7);
    rt.touch(1, Ended, 144., start - 200., 0.75);
    rt.frame(1. / 60.);
    assert!(rt.state.pdf.viewer().selected_text().is_some());
    assert_eq!(rt.state.pdf.viewer().scroll()[1], 0.);
    rt.state.pdf.viewer_mut().clear_selection();
    rt.pointer_down(144., start);
    rt.pointer_move(144., start - 200.);
    rt.pointer_up(144., start - 200.);
    rt.frame(1. / 60.);
    assert!(rt.state.pdf.viewer().selected_text().is_some());
    assert_eq!(rt.state.pdf.viewer().scroll()[1], 0.);
}

#[cfg_attr(not(target_arch = "wasm32"), tokio::test)]
#[cfg_attr(target_arch = "wasm32", test)]
async fn pdf_touch_pinch_zooms_then_one_finger_pans() {
    let mut rt = touch_preview(demo::guide()).await;
    let (x, y) = rt.find("preview-pdf-viewport").unwrap();
    let initial = rt.state.pdf.viewer().zoom();
    rt.touch(1, Started, x - 50., y, 0.);
    rt.touch(2, Started, x + 50., y, 0.01);
    rt.frame(1. / 60.);
    for i in 1..=10 {
        let dx = 50. + i as f32 * 5.;
        let time = i as f64 * 0.012;
        rt.touch(1, Moved, x - dx, y, time);
        rt.touch(2, Moved, x + dx, y, time + 0.001);
        rt.frame(1. / 60.);
    }
    rt.touch(2, Ended, x + 100., y, 0.16);
    rt.touch(1, Ended, x - 100., y, 0.17);
    rt.frame(1. / 60.);
    assert!(rt.state.pdf.viewer().zoom() > initial * 1.4);
    let start = rt.state.pdf.viewer().scroll()[0];
    rt.touch(3, Started, x, y, 1.);
    rt.touch(3, Moved, x - 80., y, 1.1);
    rt.touch(3, Ended, x - 80., y, 1.3);
    rt.frame(1. / 60.);
    assert!(rt.state.pdf.viewer().scroll()[0] > start + 50.);
    assert!(rt.state.pdf.viewer().selection().is_none());
}

#[cfg_attr(not(target_arch = "wasm32"), tokio::test)]
#[cfg_attr(target_arch = "wasm32", test)]
async fn pdf_link_requires_a_tap() {
    // Add a page-wide link as an incremental PDF update to the sample.
    let mut file = demo::guide();
    let mut data = include_str!("../demo/open-house.pdf").to_string();
    let prev = data.rfind("\nxref\n").unwrap() + 1;
    let page = data.len();
    data.push_str(
        "3 0 obj\n<< /Type /Page /Parent 2 0 R /Contents 7 0 R\n\
        /Annots [ << /Type /Annot /Subtype /Link /Rect [0 0 540 700]\n\
        /A << /S /URI /URI (https://example.org/guide) >> >> ] >>\nendobj\n",
    );
    let start = data.len();
    data.push_str(&format!(
        "xref\n3 1\n{page:010} 00000 n \ntrailer\n\
        << /Size 9 /Root 1 0 R /Prev {prev} >>\nstartxref\n{start}\n%%EOF\n"
    ));
    file.size = data.len() as u64;
    file.data = B64.encode(data).into();
    let mut rt = touch_preview(file).await;
    let (x, y) = rt.find("preview-pdf-viewport").unwrap();
    rt.touch(1, Started, x, y, 0.);
    rt.touch(1, Ended, x, y, 0.02);
    rt.frame(1. / 60.);
    assert_eq!(rt.take_url_requests(), ["https://example.org/guide"]);
    rt.touch(2, Started, x, y, 1.);
    rt.frame(1. / 60.);
    rt.touch(2, Moved, x, y - 200., 1.14);
    rt.touch(2, Ended, x, y - 200., 1.16);
    rt.frame(1. / 60.);
    assert!(rt.take_url_requests().is_empty());
}

#[cfg_attr(not(target_arch = "wasm32"), tokio::test)]
#[cfg_attr(target_arch = "wasm32", test)]
async fn pdf_from_a_message_renders_text_and_supports_page_controls() {
    let mut rt = runtime((1440., 900.));
    click(&mut rt, "row-15");
    wait_for(&mut rt, "pdf-thumbnail-file-message-0-0").await;
    click(&mut rt, "file-message-0-0");
    assert_eq!(rt.state.panel, Panel::Attachment);
    wait_for(&mut rt, "preview-pdf-viewport").await;
    assert_immediate(&rt, "preview-pdf-viewport");
    assert_immediate(&rt, "preview-download");
    let pdf = rt.state.pdf.viewer();
    assert_eq!((pdf.current_page(), pdf.page_count()), (0, 2));
    let doc = pdf.document().unwrap();
    assert!(doc.text_page(1).unwrap().text().contains("Open archive"));
    // Only standard PDF text, with no embedded font, is present in this region.
    let page = doc
        .render(&RenderRequest::page(1, 1.), &CancelToken::new())
        .unwrap();
    let ink = page
        .data
        .as_chunks::<4>()
        .0
        .iter()
        .skip(540 * 110)
        .take(540 * 50)
        .filter(|c| c[0] < 120)
        .count();
    assert!(ink > 200, "Missing PDF characters ({ink} dark pixels)");
    click(&mut rt, "pdf-next");
    assert_eq!(rt.state.pdf.viewer().current_page(), 1);
    click(&mut rt, "pdf-prev");
    assert_eq!(rt.state.pdf.viewer().current_page(), 0);
    let fit = rt.state.pdf.viewer().zoom();
    click(&mut rt, "pdf-zoom-in");
    assert!(rt.state.pdf.viewer().zoom() > fit);
    click(&mut rt, "pdf-zoom-out");
    click(&mut rt, "pdf-fit");
    assert_eq!(rt.state.pdf.viewer().fit(), Fit::Width);
    click(&mut rt, "pdf-fit");
    assert_eq!(rt.state.pdf.viewer().fit(), Fit::Page);
    press(&mut rt, Key::PageDown);
    assert!(rt.state.pdf.viewer().scroll()[1] > 0.);
    press(&mut rt, Key::Escape);
    assert_eq!(rt.state.screen, Screen::Reader);
    assert_eq!(rt.state.panel, Panel::None);
    assert!(rt.state.pdf.active().is_none());
    assert!(rt.state.pdf.viewer().tiles().is_empty());
    assert!(rt.state.preview.is_none());
    chord(&mut rt, Key::Command('o'), true, false);
    wait_for(&mut rt, "preview-pdf-viewport").await;
    assert_eq!(rt.state.pdf.viewer().current_page(), 0);
    click(&mut rt, "preview-close");
    assert_eq!(rt.state.screen, Screen::Reader);
}

#[cfg_attr(not(target_arch = "wasm32"), tokio::test)]
#[cfg_attr(target_arch = "wasm32", test)]
async fn pdf_in_a_draft_handles_invalid_data_and_ignores_a_closed_preview() {
    let mut rt = runtime((320., 720.));
    type_text(&mut rt, "c");
    let mut invalid = demo::guide();
    invalid.data = B64.encode(b"not a document").into();
    let mut valid = demo::guide();
    valid.name = "a very long PDF filename that must leave the controls accessible.PDF".into();
    valid.mime = "application/octet-stream".into();
    rt.state.editor.source.files = vec![invalid, valid];
    rt.invalidate();
    rt.frame(0.);
    click(&mut rt, "file-draft-0");
    wait_for(&mut rt, "preview-error").await;
    assert_immediate(&rt, "preview-error");
    assert_immediate(&rt, "preview-download");
    click(&mut rt, "preview-close");
    click(&mut rt, "file-draft-0");
    press(&mut rt, Key::Escape);
    click(&mut rt, "file-draft-1");
    wait_for(&mut rt, "preview-pdf-viewport").await;
    assert!(rt.state.pdf.error.is_none());
    assert_immediate(&rt, "preview-pdf-viewport");
    for key in [
        "preview-close",
        "preview-download",
        "pdf-next",
        "pdf-fit",
        "pdf-zoom-in",
    ] {
        let rect = rt
            .elements()
            .into_iter()
            .find(|el| el.key.as_deref() == Some(key))
            .unwrap()
            .rect;
        assert!(
            rect[0] >= 0. && rect[0] + rect[2] <= 320.,
            "{key} at {rect:?}"
        );
    }
    click(&mut rt, "pdf-next");
    click(&mut rt, "preview-close");
    assert_eq!(rt.state.screen, Screen::Compose);
    assert_eq!(rt.state.editor.source.files.len(), 2);
    click(&mut rt, "file-draft-1");
    wait_for(&mut rt, "preview-pdf-viewport").await;
    assert_eq!(rt.state.pdf.viewer().current_page(), 0);
    assert_eq!(rt.state.pdf.viewer().fit(), Fit::Page);
}
