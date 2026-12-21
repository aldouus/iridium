use super::*;
use crate::remote_images::RemoteImage;

fn unquote(mut text: &str) -> (usize, &str) {
    let mut depth = 0;
    while let Some(rest) = text.trim_start().strip_prefix('>') {
        depth += 1;
        text = rest.strip_prefix(' ').unwrap_or(rest);
    }
    (depth.min(8), text)
}

struct Block {
    depth: usize,
    view: El,
}

// Wrap contiguous replies together so a parent rule continues past nested quotes.
fn group(
    blocks: &mut std::iter::Peekable<impl Iterator<Item = Block>>,
    depth: usize,
    p: Palette,
) -> El {
    let mut items = col().gap(10.);
    while let Some(block) = blocks.peek() {
        if block.depth < depth {
            break;
        }
        if block.depth == depth {
            items = items.child(blocks.next().unwrap().view);
        } else {
            items = items.child(
                row()
                    .w_full()
                    .gap(10.)
                    .child(el().w(2.).fill(p.rule))
                    .child(group(blocks, depth + 1, p).w(0.).grow(1.)),
            );
        }
    }
    items
}

pub(super) fn image(
    s: &State,
    l: Layout,
    m: &Letter,
    img: &InlineImage,
    key: String,
    available: f32,
    href: Option<&str>,
) -> El {
    let width = available.max(1.).min(img.width.unwrap_or(u32::MAX) as f32);
    let file = match &img.source {
        ImageSource::Part(index) => m.files.get(*index),
        ImageSource::Remote(url) => match s.message_image(url) {
            RemoteImage::Ready(file) => Some(file),
            RemoteImage::Loading => {
                return line("Loading image…", 13., REGULAR, l.p.muted).max_w(width);
            }
            RemoteImage::Manual => {
                let url = url.clone();
                let name = if img.alt.is_empty() {
                    "Load external image".to_owned()
                } else {
                    format!("Load external image · {}", img.alt)
                };
                let contents = if width < 90. {
                    icon(&DOWN, width.min(13.)).color(l.p.muted)
                } else {
                    line(&name, 13., REGULAR, l.p.muted)
                };
                return button(&key, &name, l.p)
                    .max_w(width)
                    .help(name.clone())
                    .h(32.)
                    .px(if width < 90. { 0. } else { 8. })
                    .fill(l.p.side)
                    .child(contents)
                    .on_press(move |s: &mut State| s.load_external_image(&url));
            }
        },
    };
    if let Some(file) = file {
        attachments::inline(s, l, file, width, key, href)
    } else {
        label(&img.alt, 13., REGULAR, l.p.muted)
            .w_full()
            .wrap_anywhere()
    }
}

pub(super) fn render(s: &State, l: Layout, m: &Letter, index: usize) -> El {
    if let Some(blocks) = m.layout.as_deref().filter(|blocks| !blocks.is_empty()) {
        return html::render(s, l, m, index, blocks);
    }
    let mut blocks = Vec::new();
    let mut text = String::new();
    let mut depth = 0;
    let mut images = m.inline.iter().flatten().peekable();
    let flush = |blocks: &mut Vec<Block>, depth, text: &mut String| {
        if !text.is_empty() {
            blocks.push(Block {
                depth,
                view: paragraph(text, l.p),
            });
            text.clear();
        }
    };
    let body = m.display_body.as_deref().unwrap_or(&m.body);
    let quoted = history::plain_range(body, index > 0 || !m.in_reply_to.is_empty());
    let revealed = s.revealed_history.contains(&index);
    for (n, line) in body.split('\n').enumerate() {
        let img = images.next_if(|img| img.line == n);
        if let Some(range) = &quoted {
            if n == range.start {
                flush(&mut blocks, depth, &mut text);
                if revealed {
                    blocks.push(Block {
                        depth: 0,
                        view: history::toggle(index, true, l),
                    });
                }
            }
            if !revealed && range.contains(&n) {
                continue;
            }
        }
        let (level, line) = unquote(line.trim_end());
        if level != depth || line.is_empty() || img.is_some() {
            flush(&mut blocks, depth, &mut text);
        }
        depth = level;
        if let Some(img) = img {
            blocks.push(Block {
                depth,
                view: row().w_full().center().child(image(
                    s,
                    l,
                    m,
                    img,
                    format!("inline-{index}-{n}"),
                    body_width(s, l) - depth as f32 * 12.,
                    None,
                )),
            });
        } else if !line.is_empty() {
            if !text.is_empty() {
                text.push('\n');
            }
            text.push_str(line);
        }
    }
    flush(&mut blocks, depth, &mut text);
    let view = group(&mut blocks.into_iter().peekable(), 0, l.p).w_full();
    if quoted.is_some() && !revealed {
        view.child(history::toggle(index, false, l))
    } else {
        view
    }
}
