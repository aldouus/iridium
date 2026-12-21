use super::*;
use crate::mime::layout::{Alignment, Block, Content, Frame, Run, Width};

pub(super) fn blue(dark: bool) -> Color {
    if dark {
        Color::srgb_u8(133, 207, 250)
    } else {
        Color::srgb_u8(14, 111, 175)
    }
}

fn brightness([r, g, b]: [u8; 3]) -> u32 {
    (299 * r as u32 + 587 * g as u32 + 114 * b as u32) / 1000
}

// Extend an explicit paper color on the body or outer table through the
// message header. An isolated button or banner must not recolor the thread.
pub(super) fn palette(mail: &Letter, inherited: Palette) -> Palette {
    let mut blocks = mail.layout.as_deref().unwrap_or_default();
    while let [block] = blocks {
        let Content::Column(children) = &block.content else {
            break;
        };
        if let Some([r, g, b]) = block.frame.background {
            if r.min(g).min(b) >= 210 {
                return Palette {
                    bg: Color::srgb_u8(r, g, b),
                    ..Palette::new(false)
                };
            }
            break;
        }
        blocks = children;
    }
    inherited
}

fn ink(rgb: Option<[u8; 3]>, dark: bool, link: bool) -> Color {
    let Some(rgb) = rgb else {
        return if link {
            blue(dark)
        } else {
            gray(if dark { 246 } else { 18 })
        };
    };
    let value = brightness(rgb);
    if dark && value < 136 || !dark && value > 165 {
        if link {
            return blue(dark);
        }
        return gray(if dark {
            (250 - value).max(158) as u8
        } else {
            (255 - value).max(20) as u8
        });
    }
    Color::srgb_u8(rgb[0], rgb[1], rgb[2])
}

fn rich(runs: &[Run], align: Alignment, dark: bool, button: bool) -> El {
    let mut string = String::new();
    let mut spans = vec![];
    let mut links = vec![];
    let mut height = 0.;
    let mut size = 0.;
    for run in runs {
        let f = &run.font;
        let start = string.len();
        string.push_str(&run.text);
        let end = string.len();
        let color = ink(f.color, dark, f.link.is_some());
        let mut span = rune::Span::new(start, end).color(color).size(f.size as f32);
        if f.bold {
            span = span.weight(600.);
        }
        if f.italic {
            span = span.italic();
        }
        if f.mono {
            span = span.mono();
        }
        if f.underline {
            span = span.underline(color);
        }
        spans.push(span);
        if let Some(url) = &f.link {
            // A button handles the whole padded box as a single link.
            if !button {
                links.push(rune::Link::new(start..end, url.clone()).help(url.clone()));
            }
        } else {
            let mut offset = 0;
            for url in crate::mime::links(&run.text) {
                let Some(n) = run.text[offset..].find(url) else {
                    continue;
                };
                let pos = start + offset + n;
                offset += n + url.len();
                spans.push(rune::Span::new(pos, pos + url.len()).color(blue(dark)));
                links.push(
                    rune::Link::new(pos..pos + url.len(), url.to_owned()).help(url.to_owned()),
                );
            }
        }
        let line = if f.line == 0 {
            f.size as f32 * 1.5
        } else {
            f.line as f32
        };
        height = f32::max(height, line);
        size = f32::max(size, f.size as f32);
    }
    let mut item = text(string)
        .font(TextStyle::new(size, REGULAR).lh(height.max(size * 1.16)))
        .spans(spans)
        .wrap_anywhere()
        .align(match align {
            Alignment::Center => rune::Align::Center,
            Alignment::Right => rune::Align::End,
            _ => rune::Align::Start,
        });
    if button {
        return item;
    }
    item = item.w_full().selectable(true);
    for link in links {
        item = item.link(link);
    }
    item.on_link(|s: &mut State, url, tx| {
        if crate::mime::web_url(url) && tx.open_url(url).is_err() {
            s.toast("Iridium could not open the link.");
        }
    })
}

fn button_link(block: &Block) -> Option<(&[Run], &str)> {
    block.frame.background?;
    if !block.frame.fit && block.frame.radius == 0 && block.frame.padding == [0; 4] {
        return None;
    }
    let Content::Column(children) = &block.content else {
        return None;
    };
    let [only] = children.as_slice() else {
        return None;
    };
    let Content::Text(runs) = &only.content else {
        return None;
    };
    let url = runs.first()?.font.link.as_deref()?;
    (runs.iter().all(|r| r.font.link.as_deref() == Some(url)) && crate::mime::web_url(url))
        .then_some((runs, url))
}

fn aligned(item: El, align: Alignment, image: bool) -> El {
    let mut line = row().w_full().center_y();
    match align {
        Alignment::Right => line = line.child(spacer()),
        Alignment::Left => (),
        Alignment::Center => line = line.center(),
        Alignment::Auto if image => line = line.center(),
        _ => (),
    }
    line.child(item)
}

fn length(w: Width, available: f32) -> f32 {
    match w {
        Width::Px(w) => w as f32,
        Width::Percent(pc) => available * pc as f32 / 100.,
    }
    .min(available)
    .max(1.)
}

fn preferred(frame: &Frame, available: f32) -> f32 {
    let mut size = frame.width.map_or(available, |w| length(w, available));
    if let Some(w) = frame.max_width {
        size = size.min(length(w, available));
    }
    size
}

struct Reader<'a> {
    state: &'a State,
    layout: Layout,
    mail: &'a Letter,
    index: usize,
    found_history: bool,
}

fn text_part(runs: &[Run]) -> history::Part {
    match runs {
        [run] => history::classify(&run.text),
        // A mailto link and a bold name often split the attribution into several runs.
        _ if runs.iter().map(|r| r.text.len()).sum::<usize>() <= 1024 => {
            history::classify(&runs.iter().map(|r| r.text.as_str()).collect::<String>())
        }
        _ => history::Part::Body,
    }
}

fn part(block: &Block) -> history::Part {
    use history::Part::*;
    let children = match &block.content {
        Content::Space(_) | Content::Rule => return Space,
        Content::Text(runs) => return text_part(runs),
        Content::Column(children) => children,
        _ => return Body,
    };
    let mut parts = children.iter().map(part).filter(|p| *p != Space);
    let first = parts.next().unwrap_or(Space);
    // Gmail wraps forwards in a gmail_quote container too.
    if first == Forward {
        return Forward;
    }
    if block.frame.quote {
        return if block.frame.cited { Cited } else { Quote };
    }
    match (first, parts.next()) {
        // Recurse into a mixed container so text after the blockquote stays visible.
        (Attribution | Wrote, Some(Quote | Cited)) => {
            if parts.next().is_some() {
                Body
            } else {
                Cited
            }
        }
        (Quote | Cited, Some(Signature)) => Body,
        _ if block.frame.cited => Cited,
        (From, Some(Sent)) if parts.take(10).any(|p| p == Subject) => Original,
        (only, None) => only,
        _ => Body,
    }
}

impl Reader<'_> {
    fn column(&mut self, blocks: &[Block], width: f32, dark: bool) -> El {
        if !self.found_history && blocks.len() > 1 {
            let parts = blocks.iter().map(part).collect::<Vec<_>>();
            let reply = self.index > 0 || !self.mail.in_reply_to.is_empty();
            if let Some(range) = history::range(&parts, reply) {
                self.found_history = true;
                let open = self.state.revealed_history.contains(&self.index);
                let view = self.items(&blocks[..range.start], width, dark);
                let toggle = history::toggle(self.index, open, self.layout);
                return if open {
                    view.child(toggle)
                        .child(self.items(&blocks[range.start..], width, dark))
                } else {
                    view.child(self.items(&blocks[range.end..], width, dark))
                        .child(toggle)
                };
            }
        }
        self.items(blocks, width, dark)
    }

    fn items(&mut self, blocks: &[Block], width: f32, dark: bool) -> El {
        let mut column = col().w_full();
        let mut remaining = blocks;
        while let Some((first, rest)) = remaining.split_first() {
            // Adjacent small inline images form one line, e.g. linked social icons.
            let count = remaining
                .iter()
                .take_while(|b| {
                    matches!(b.content, Content::Picture(..))
                        && matches!(b.frame.width, Some(Width::Px(1..=96)))
                        && b.frame.align == first.frame.align
                })
                .count();
            if count > 1 {
                let mut icons = row().center_y().gap(9.).flex_wrap().max_w(width);
                for block in &remaining[..count] {
                    icons =
                        icons.child(self.block(block, preferred(&block.frame, width), dark, true));
                }
                column = column.child(aligned(icons, first.frame.align, true));
                remaining = &remaining[count..];
            } else {
                column = column.child(self.block(first, width, dark, false));
                remaining = rest;
            }
        }
        column
    }

    fn cells(&mut self, cells: &[Block], width: f32, dark: bool) -> El {
        let n = cells.len();
        if n == 0 {
            return el();
        }
        let mut sizes = vec![0.; n];
        let mut flexible = 0;
        let mut taken = 0.;
        for (cell, size) in cells.iter().zip(&mut sizes) {
            if let Some(request) = cell.frame.width {
                *size = length(request, width);
                taken += *size;
            } else {
                flexible += 1;
            }
        }
        // Reserve room for automatic columns before shrinking oversized fixed tables.
        let min = (width / n as f32).min(44.);
        let scale = ((width - min * flexible as f32) / taken.max(1.)).min(1.);
        let share = (width - taken * scale) / flexible.max(1) as f32;
        let mut line = row().w_full().center_y();
        for (cell, requested) in cells.iter().zip(sizes) {
            let w = if requested == 0. {
                share
            } else {
                requested * scale
            };
            line = line.child(self.block(cell, w, dark, true));
        }
        line
    }

    fn block(&mut self, block: &Block, available: f32, dark: bool, in_row: bool) -> El {
        let f = &block.frame;
        let picture = matches!(block.content, Content::Picture(..));
        let width = if in_row {
            available
        } else {
            preferred(f, available)
        };
        let [top, right, bottom, left] = f.padding.map(|x| x as f32);
        let max_pad = (width * 0.14).min(if self.layout.phone { 18. } else { 64. });
        let left = left.min(max_pad);
        let right = right.min(max_pad);
        let indent = if f.quote { (width * 0.1).min(12.) } else { 0. };
        let inner = (width - left - right - indent).max(1.);
        let mut outer = col()
            .pt(top)
            .pl(left)
            .pr(right)
            .pb(bottom)
            .radius(f.radius as f32);
        let mut dark = dark;
        if let Some([r, g, b]) = f.background {
            dark = brightness([r, g, b]) < 148;
            outer = outer.fill(Color::srgb_u8(r, g, b));
        }
        let color = f
            .border_color
            .map_or(self.layout.p.rule, |[r, g, b]| Color::srgb_u8(r, g, b));
        if f.border != [0; 4] {
            outer = outer.border_sides(f.border.map(f32::from), color);
        }
        let action = button_link(block);
        let compact = action.is_some() && f.fit && !in_row;
        outer = if compact {
            outer.max_w(width)
        } else {
            outer.w(width)
        };
        let mut view = if let Some((runs, url)) = action {
            let label = runs.iter().map(|r| r.text.as_str()).collect::<String>();
            let url = url.to_owned();
            outer = outer
                .center()
                .role("link")
                .label(label)
                .help(url.clone())
                .focusable(true)
                .on_press(move |s: &mut State, tx: &mut Tx| {
                    if tx.open_url(&url).is_err() {
                        s.toast("Iridium could not open the link.");
                    }
                });
            rich(runs, Alignment::Center, dark, true).max_w(inner)
        } else {
            match &block.content {
                Content::Column(children) => self.column(children, inner, dark),
                Content::Row(children) => self.cells(children, inner, dark),
                Content::Space(h) => el().h(*h as f32),
                Content::Rule => el().w_full().h(1.).fill(color),
                Content::Text(runs) => rich(runs, f.align, dark, false),
                Content::Picture(n, href) => {
                    let Some(image) = self.mail.inline.as_ref().and_then(|v| v.get(*n)) else {
                        return el();
                    };
                    let elem = message::image(
                        self.state,
                        self.layout,
                        self.mail,
                        image,
                        format!("inline-{}-{}", self.index, image.line),
                        inner,
                        href.as_deref(),
                    );
                    aligned(elem, f.align, true)
                }
            }
        };
        if f.quote {
            view = row()
                .w_full()
                .child(el().w(indent.min(2.)).fill(self.layout.p.rule))
                .child(el().w((indent - 2.).max(0.)))
                .child(view.w(0.).grow(1.));
        }
        outer = outer.child(view);
        if !in_row && (compact || width < available) {
            let place = if f.placement == Alignment::Auto {
                f.align
            } else {
                f.placement
            };
            aligned(outer, place, picture)
        } else {
            outer
        }
    }
}

pub(super) fn render(
    state: &State,
    layout: Layout,
    mail: &Letter,
    index: usize,
    blocks: &[Block],
) -> El {
    Reader {
        state,
        layout,
        mail,
        index,
        found_history: false,
    }
    .column(blocks, body_width(state, layout), layout.p.dark)
    .key(format!("html-{index}"))
}
