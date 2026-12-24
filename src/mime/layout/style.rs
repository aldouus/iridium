use super::*;
use cssparser::{Parser as CssParser, ParserInput, Token};

pub(super) struct Sheet(Vec<(Selector, String)>);

impl Sheet {
    pub fn read(doc: &Html) -> Self {
        // Accept simple newsletter classes. Never load external fonts, images or CSS.
        let mut rules = vec![];
        let mut budget = 65536;
        for sheet in doc
            .select(&Selector::parse("style").unwrap())
            .flat_map(|node| node.text())
        {
            // Skip an entire unsupported at-rule. A mobile-only display:none
            // inside @media must never leak into the desktop layout.
            let mut input = ParserInput::new(sheet);
            let mut parser = CssParser::new(&mut input);
            let mut start = parser.position();
            for _ in 0..65536 {
                let end = parser.position();
                match parser.next() {
                    Ok(Token::CurlyBracketBlock) => (),
                    Ok(Token::Semicolon) => {
                        start = parser.position();
                        continue;
                    }
                    Ok(_) => continue,
                    Err(_) => break,
                }
                let selector = parser.slice(start..end);
                let attrs = parser.parse_nested_block::<_, _, ()>(|block| {
                    let start = block.position();
                    while block.next().is_ok() {}
                    Ok(block.slice_from(start))
                });
                start = parser.position();
                let Ok(attrs) = attrs else {
                    continue;
                };
                let selector = selector.rsplit("*/").next().unwrap_or("").trim();
                if selector.len() > 128
                    || attrs.len() > 2048
                    || selector.contains(['@', ':', '[', '(', '~', '+'])
                    || selector.split_whitespace().count() > 5
                {
                    continue;
                }
                if let Ok(selector) = Selector::parse(selector) {
                    if rules.len() == 128 || attrs.len() > budget {
                        return Self(rules);
                    }
                    budget -= attrs.len();
                    rules.push((selector, attrs.to_ascii_lowercase()));
                }
            }
        }
        Self(rules)
    }
}

#[derive(Clone, Default)]
pub(super) struct Style {
    pub frame: Frame,
    pub font: Font,
    pub hidden: bool,
    pub row: bool,
    pub block: bool,
    pub pre: bool,
    pub height: Option<u16>,
    pub cells: u16,
}

fn pixels(s: &str) -> Option<u16> {
    let (n, scale) = if let Some(n) = s.strip_suffix("pt") {
        (n, 4. / 3.)
    } else if let Some(n) = s.strip_suffix("rem").or_else(|| s.strip_suffix("em")) {
        (n, 15.)
    } else {
        (s.trim_end_matches("px"), 1.)
    };
    let v = n.trim().parse::<f32>().ok()? * scale;
    (v.is_finite() && v >= 0.).then(|| v.round().min(2048.) as u16)
}

fn width(s: &str) -> Option<Width> {
    if let Some(p) = s.strip_suffix('%') {
        return pixels(p).map(|n| Width::Percent(n.min(100) as u8));
    }
    pixels(s).map(Width::Px)
}

fn color(s: &str) -> Option<[u8; 3]> {
    let raw = s.trim_start_matches('#');
    if raw.is_ascii() && raw.len() == 6 {
        return Some([
            u8::from_str_radix(&raw[..2], 16).ok()?,
            u8::from_str_radix(&raw[2..4], 16).ok()?,
            u8::from_str_radix(&raw[4..], 16).ok()?,
        ]);
    }
    if raw.is_ascii() && raw.len() == 3 {
        let mut digits = raw.chars().map(|c| c.to_digit(16).map(|d| d as u8 * 17));
        return Some([digits.next()??, digits.next()??, digits.next()??]);
    }
    if let Some(channels) = raw.strip_prefix("rgb(").and_then(|s| s.strip_suffix(')')) {
        let mut parts = channels.split(',').map(|s| s.trim().parse().ok());
        return Some([parts.next()??, parts.next()??, parts.next()??]);
    }
    match raw {
        "black" => Some([0; 3]),
        "white" => Some([255; 3]),
        "gray" | "grey" => Some([128; 3]),
        "red" => Some([255, 0, 0]),
        "blue" => Some([0, 0, 255]),
        _ => None,
    }
}

fn edges(s: &str) -> [u16; 4] {
    let v: Vec<_> = s
        .split_whitespace()
        .take(4)
        .map(|n| pixels(n).unwrap_or(0).min(72))
        .collect();
    match *v.as_slice() {
        [a, b, c, d] => [a, b, c, d],
        [a, b, c] => [a, b, c, b],
        [a, b] => [a, b, a, b],
        [a] => [a; 4],
        _ => [0; 4],
    }
}

impl Style {
    pub fn child(&self, el: ElementRef<'_>, css: &Sheet) -> Self {
        let tag = el.value().name();
        let mut style = Self {
            font: self.font.clone(),
            pre: self.pre,
            cells: self.cells,
            ..Self::default()
        };
        let mut margin = [0; 4];
        // A reply container is distinct from a quotation in the author's prose.
        style.frame.cited = tag == "blockquote"
            && el
                .attr("type")
                .is_some_and(|v| v.eq_ignore_ascii_case("cite"))
            || el.value().classes().any(|class| {
                matches!(
                    class,
                    "gmail_quote" | "gmail_quote_container" | "yahoo_quoted" | "protonmail_quote"
                )
            });
        match tag {
            "p" => margin[2] = 13,
            "blockquote" => {
                margin = [6, 0, 6, 0];
                style.frame.quote = true;
            }
            "hr" => margin = [14, 0, 14, 0],
            "h1" | "h2" | "h3" | "h4" | "h5" | "h6" => {
                style.font.size = match tag {
                    "h1" => 24,
                    "h2" => 21,
                    "h3" => 18,
                    _ => 16,
                };
                style.font.bold = true;
                margin = [6, 0, 10, 0];
            }
            "th" | "b" | "strong" => style.font.bold = true,
            "i" | "em" => style.font.italic = true,
            "u" => style.font.underline = true,
            "pre" => {
                style.font.mono = true;
                style.pre = true;
            }
            "code" | "tt" => style.font.mono = true,
            "small" => style.font.size = 12,
            "center" => style.frame.align = Alignment::Center,
            "tr" => style.row = el.child_elements().nth(1).is_some(),
            "table" => style.cells = el.attr("cellpadding").and_then(pixels).unwrap_or(0).min(50),
            _ => (),
        }
        if tag == "td" || tag == "th" {
            style.frame.padding = [self.cells; 4];
        }
        if tag == "a" {
            style.font.link = el
                .attr("href")
                .map(str::trim)
                .filter(|s| s.len() <= 8192 && web_url(s))
                .map(String::from);
            if style.font.link.is_some() {
                // Use the reader's link color unless the sender styles this link.
                style.font.color = None;
            }
        }
        for attr in ["width", "height", "align", "color", "bgcolor"] {
            if let Some(v) = el.attr(attr) {
                // A centered table does not center every paragraph in its cells.
                let attr = if tag == "table" && attr == "align" {
                    "float"
                } else {
                    attr
                };
                style.apply(attr, &v.trim().to_ascii_lowercase(), &mut margin);
            }
        }
        let inline = el.attr("style").unwrap_or("").to_ascii_lowercase();
        for attrs in css
            .0
            .iter()
            .filter(|(sel, _)| sel.matches(&el))
            .map(|(_, s)| s.as_str())
            .chain([inline.as_str()])
        {
            for part in attrs.split(';') {
                if let Some((name, value)) = part.split_once(':') {
                    let name = name.trim();
                    let value = value.trim().trim_end_matches("!important").trim();
                    match (name, value) {
                        ("text-align", "inherit" | "unset") => style.frame.align = self.frame.align,
                        ("color", "inherit" | "unset" | "currentcolor") => {
                            style.font.color = self.font.color
                        }
                        _ => style.apply(name, value, &mut margin),
                    }
                }
            }
        }
        // Newsletter wrappers center the column as a whole. A table or a
        // bounded content column starts its own text flow. Keep any explicit
        // alignment on that element, including CSS inherited by its cells.
        let frame = &mut style.frame;
        let column = matches!(tag, "div" | "main" | "article" | "section")
            && (matches!(frame.width, Some(Width::Px(_)))
                || matches!(frame.max_width, Some(Width::Px(_))));
        if tag == "table" || column {
            if frame.placement == Alignment::Auto {
                frame.placement = self.frame.align;
            }
        } else if frame.align == Alignment::Auto {
            frame.align = self.frame.align;
        }
        style.hidden |= el.attr("hidden").is_some() || (style.height == Some(0) && tag == "img");
        style.frame.fit = tag == "a"
            && !style.block
            && style.frame.width.is_none()
            && style.frame.background.is_some();
        for (pad, space) in style.frame.padding.iter_mut().zip(margin) {
            *pad = (*pad + space).min(80);
        }
        style
    }

    fn apply(&mut self, name: &str, v: &str, margin: &mut [u16; 4]) {
        let f = &mut self.frame;
        match name {
            "display" => {
                self.hidden |= v == "none";
                self.row |= v == "flex" || v == "table-row";
                self.block = matches!(v, "block" | "table" | "flex");
            }
            "visibility" if v == "hidden" => self.hidden = true,
            "opacity" if v == "0" => self.hidden = true,
            "mso-hide" if v == "all" => self.hidden = true,
            "max-height" if pixels(v) == Some(0) => self.hidden = true,
            "height" => self.height = pixels(v),
            "width" => f.width = width(v),
            "max-width" => f.max_width = width(v),
            "text-align" | "align" | "float" => {
                let align = if name == "float" {
                    &mut f.placement
                } else {
                    &mut f.align
                };
                *align = match v {
                    "center" | "middle" => Alignment::Center,
                    "left" | "start" => Alignment::Left,
                    "justify" | "initial" if name == "text-align" => Alignment::Left,
                    "right" | "end" => Alignment::Right,
                    _ => *align,
                }
            }
            "color" => self.font.color = color(v),
            "background" | "bgcolor" | "background-color" => {
                f.background = color(v).or_else(|| v.split_whitespace().find_map(color))
            }
            "border-radius" => {
                f.radius = if v == "50%" {
                    36
                } else {
                    pixels(v).unwrap_or_default().min(36)
                }
            }
            "border" | "border-top" | "border-right" | "border-bottom" | "border-left" => {
                let size = if v.contains("solid") {
                    v.split_whitespace().find_map(pixels).unwrap_or(1).min(8) as u8
                } else {
                    0
                };
                match name {
                    "border-top" => f.border[0] = size,
                    "border-right" => f.border[1] = size,
                    "border-bottom" => f.border[2] = size,
                    "border-left" => f.border[3] = size,
                    _ => f.border = [size; 4],
                }
                if let Some(rgb) = v.split_whitespace().find_map(color) {
                    f.border_color = Some(rgb);
                }
            }
            "font-size" => {
                if let Some(n) = pixels(v) {
                    self.font.size = n.clamp(10, 38);
                }
            }
            "font-weight" => {
                self.font.bold = v == "bold" || v.parse::<u16>().is_ok_and(|n| n >= 600)
            }
            "font-style" => self.font.italic = v == "italic",
            "font-family" => self.font.mono = v.contains("monospace") || v.contains("courier"),
            "text-decoration" => self.font.underline = v.contains("underline"),
            "white-space" => self.pre = matches!(v, "pre" | "pre-wrap"),
            "line-height" => {
                let line = if let Ok(n) = v.parse::<f32>() {
                    (self.font.size as f32 * n) as u16
                } else {
                    pixels(v).unwrap_or(0)
                };
                self.font.line = line.min(60);
            }
            "padding" => f.padding = edges(v),
            "margin" => {
                *margin = edges(v);
                if v.contains("auto") {
                    f.placement = Alignment::Center;
                }
            }
            _ => {
                if let Some((key, side)) = name.split_once('-') {
                    let Some(idx) = ["top", "right", "bottom", "left"]
                        .iter()
                        .position(|x| *x == side)
                    else {
                        return;
                    };
                    let size = pixels(v).unwrap_or_default().min(72);
                    match key {
                        "padding" => f.padding[idx] = size,
                        "margin" => margin[idx] = size,
                        _ => (),
                    }
                }
            }
        }
    }
}
