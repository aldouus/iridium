use crate::mail::*;
use base64::{
    Engine,
    engine::general_purpose::{STANDARD, URL_SAFE_NO_PAD as B64},
};
use mail_builder::{MessageBuilder, headers::content_type::ContentType, mime::MimePart};
use mail_parser::MessageParser;
use std::collections::HashMap;

pub use mail_parser::decoders::html::html_to_text;

pub fn pdf_type(mime: &str) -> bool {
    let mime = mime.split(';').next().unwrap_or_default().trim();
    mime.eq_ignore_ascii_case("application/pdf") || mime.eq_ignore_ascii_case("application/x-pdf")
}

pub fn addresses(input: &str) -> Vec<String> {
    if input.contains(['\r', '\n']) {
        return vec![];
    }
    let header = format!("To: {input}\r\n\r\n");
    let Some(msg) = MessageParser::default().parse(header.as_bytes()) else {
        return vec![];
    };
    msg.to()
        .into_iter()
        .flat_map(|a| a.iter())
        .filter_map(|a| a.address())
        .map(|s| s.trim().to_lowercase())
        .collect()
}

pub fn reply(thread: &str, m: &Letter, aliases: &[String], all: bool, forward: bool) -> Draft {
    let mut draft = Draft {
        from: aliases.first().cloned().unwrap_or_default(),
        subject: m.subject.clone(),
        ..Draft::default()
    };
    if forward {
        if !draft.subject.to_lowercase().starts_with("fwd:") {
            draft.subject.insert_str(0, "Fwd: ")
        }
        draft.body = format!(
            "\n\n---------- Forwarded message ----------\nFrom: {}\nSubject: {}\nTo: {}\n\n{}",
            m.from, m.subject, m.to, m.body
        );
        draft.files = m.files.clone();
        return draft;
    }
    if !draft.subject.to_lowercase().starts_with("re:") {
        draft.subject.insert_str(0, "Re: ")
    }
    draft.thread = thread.to_owned();
    draft.reply = m.reference.clone();
    draft.references = m.references.clone();
    let mut seen: Vec<_> = aliases.iter().map(|a| a.to_lowercase()).collect();
    let mut unique = |input: &str| {
        addresses(input)
            .into_iter()
            .filter(|a| {
                if seen.contains(a) {
                    false
                } else {
                    seen.push(a.clone());
                    true
                }
            })
            .collect::<Vec<_>>()
    };
    let mut to = unique(if m.reply_to.is_empty() {
        &m.from
    } else {
        &m.reply_to
    });
    if to.is_empty() || all {
        to.extend(unique(&m.to))
    }
    if all {
        draft.cc = unique(&m.cc).join(", ")
    }
    draft.to = to.join(", ");
    draft
}

pub fn escape(text: &str) -> String {
    text.replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
        .replace('"', "&quot;")
        .replace('\n', "<br>")
}

pub(crate) fn web_url(value: &str) -> bool {
    url::Url::parse(value).is_ok_and(|url| {
        matches!(url.scheme(), "https" | "http")
            && url.has_host()
            && url.username().is_empty()
            && url.password().is_none()
    })
}

pub(crate) fn meeting_url(value: &str) -> bool {
    value.starts_with("https://")
        && url::Url::parse(value).is_ok_and(|url| {
            url.host_str().is_some_and(|host| {
                [
                    "meet.google.com",
                    "teams.microsoft.com",
                    "teams.live.com",
                    "zoom.us",
                    "zoom.com",
                    "webex.com",
                ]
                .iter()
                .any(|domain| host == *domain || host.ends_with(&format!(".{domain}")))
            })
        })
}

pub fn links(text: &str) -> impl Iterator<Item = &str> {
    text.split_whitespace()
        .map(|s| s.trim_matches(['<', '>', '(', ')', '.', ',', '"', '\'', '!', '?']))
        .filter(|s| s.starts_with("https://") || s.starts_with("http://"))
        .filter(|s| web_url(s))
}

mod invitation;
pub mod layout;
pub use invitation::{calendar_part, invitations};

// Extract links without passing untrusted markup to the host.
pub fn anchor_urls(html: &str, body: &str) -> Vec<String> {
    use html5gum::{Token, Tokenizer};
    let mut seen: std::collections::HashSet<&str> = links(body).collect();
    let mut out = Vec::new();
    let mut ignored = None;
    for token in Tokenizer::new(html).flatten() {
        match token {
            Token::EndTag(t) if ignored.as_ref() == Some(&t.name) => ignored = None,
            Token::StartTag(t) if ignored.is_none() => match t.name.as_slice() {
                b"style" | b"script" | b"template" => ignored = Some(t.name),
                b"a" => {
                    if let Some(href) = t.attributes.get(b"href".as_slice())
                        && let Ok(raw) = std::str::from_utf8(&href.value)
                        && web_url(raw)
                    {
                        out.push(raw.to_owned());
                    }
                }
                _ => (),
            },
            _ => (),
        }
    }
    out.iter()
        .filter(|v| seen.insert(v.as_str()))
        .cloned()
        .collect()
}

fn html(body: &str, redirects: &HashMap<String, String>, pixel: Option<&str>) -> String {
    let mut out = String::new();
    let mut rest = body;
    for link in links(body) {
        if let Some((prefix, tail)) = rest.split_once(link) {
            let href = redirects.get(link).map_or(link, String::as_str);
            out.push_str(&format!(
                "{}<a href=\"{}\">{}</a>",
                escape(prefix),
                escape(href),
                escape(link)
            ));
            rest = tail;
        }
    }
    out.push_str(&escape(rest));
    if let Some(url) = pixel {
        out.push_str(&format!(
            "<img width=\"1\" height=\"1\" src=\"{}\">",
            escape(url)
        ))
    }
    out
}

pub fn valid(d: &Draft, save: bool) -> bool {
    if [
        &d.from,
        &d.to,
        &d.cc,
        &d.bcc,
        &d.subject,
        &d.reply,
        &d.references,
    ]
    .iter()
    .any(|s| s.contains(['\r', '\n']))
    {
        return false;
    }
    if !save && d.to.trim().is_empty() {
        return false;
    }
    [&d.from, &d.to, &d.cc, &d.bcc].iter().all(|s| {
        let parsed = addresses(s);
        s.trim().is_empty()
            || (!parsed.is_empty()
                && parsed.iter().all(|a| {
                    a.split_once('@').is_some_and(|(l, r)| {
                        !l.is_empty()
                            && !r.is_empty()
                            && !r.contains('@')
                            && !a.contains(char::is_whitespace)
                    })
                }))
    })
}

pub fn encode(
    d: &Draft,
    id: &str,
    redirects: &HashMap<String, String>,
    pixel: Option<&str>,
) -> Result<String, &'static str> {
    if !valid(d, true) {
        return Err("Invalid message header.");
    }
    // Explicit IDs, times and boundaries also work on wasm32 without a system clock.
    let mut msg = MessageBuilder::new()
        .date(now())
        .message_id(id)
        .subject(d.subject.as_str());
    if let Some(from) = addresses(&d.from).first() {
        msg = msg.from(from.clone())
    }
    if !d.to.is_empty() {
        msg = msg.to(addresses(&d.to))
    }
    if !d.cc.is_empty() {
        msg = msg.cc(addresses(&d.cc))
    }
    if !d.bcc.is_empty() {
        msg = msg.bcc(addresses(&d.bcc))
    }
    if !d.reply.is_empty() {
        let id = d.reply.trim_matches(['<', '>']);
        let mut refs: Vec<_> = d
            .references
            .split_whitespace()
            .map(|v| v.trim_matches(['<', '>']))
            .collect();
        if refs.last() != Some(&id) {
            refs.push(id)
        }
        msg = msg.in_reply_to(id).references(refs);
    }
    let multipart = |kind| ContentType::new(kind).attribute("boundary", uid());
    let mut rich = if d.rich.is_empty() {
        html(&d.body, redirects, pixel)
    } else {
        let mut markup = rune::TextEdit::from_html_with_color(&d.rich).to_html();
        for (url, target) in redirects {
            markup = markup.replace(
                &format!("href=\"{}\"", escape(url)),
                &format!("href=\"{}\"", escape(target)),
            );
        }
        markup + &html("", redirects, pixel)
    };
    let mut attachments = vec![];
    for (i, file) in d.files.iter().enumerate() {
        if file.name.contains(['\r', '\n'])
            || file.mime.contains(['\r', '\n'])
            || file.data.is_empty()
        {
            return Err("Invalid attachment.");
        }
        let bytes = B64
            .decode(file.data.as_bytes())
            .map_err(|_| "Invalid attachment data.")?;
        let part = MimePart::new(file.mime.as_str(), bytes);
        if file.mime.starts_with("image/") {
            let cid = format!("image-{i}@iridium");
            rich.push_str(&format!(
                "<br><img src=\"cid:{cid}\" alt=\"{}\">",
                escape(&file.name)
            ));
            attachments.push(part.inline().cid(cid));
        } else {
            attachments.push(part.attachment(file.name.as_str()))
        }
    }
    let alt = MimePart::new(
        multipart("multipart/alternative"),
        vec![
            MimePart::new("text/plain", d.body.as_str()),
            MimePart::new("text/html", rich),
        ],
    );
    let body = if attachments.is_empty() {
        alt
    } else {
        attachments.insert(0, alt);
        MimePart::new(multipart("multipart/mixed"), attachments)
    };
    Ok(B64.encode(
        msg.body(body)
            .write_to_vec()
            .map_err(|_| "The message could not be encoded.")?,
    ))
}

pub fn data_image(data: &str) -> Option<File> {
    let (mime, raw) = data.strip_prefix("data:")?.split_once(";base64,")?;
    if !matches!(
        mime,
        "image/png" | "image/jpeg" | "image/gif" | "image/webp"
    ) {
        return None;
    }
    let bytes = STANDARD.decode(raw.trim()).ok()?;
    Some(File {
        name: format!("image.{}", &mime[6..]),
        mime: mime.into(),
        data: B64.encode(bytes).into(),
        ..File::default()
    })
}
