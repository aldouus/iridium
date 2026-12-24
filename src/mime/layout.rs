//! Convert untrusted HTML into a bounded, inert document for Rune. The reader
//! renders this document directly and never executes sender HTML or CSS.
use super::*;
use scraper::{ElementRef, Html, Selector};
use serde::{Deserialize, Serialize};
mod style;
use style::{Sheet, Style};

const VERSION: u8 = 2;

pub fn needs_refresh(m: &Letter) -> bool {
    // Rebuild HTML on open. Only the original cache format lost layouts
    // while retaining links. Leave plain text in newer caches alone.
    m.incomplete
        || m.layout.as_ref().is_none_or(|blocks| {
            (m.layout_version < VERSION && !blocks.is_empty())
                || (m.layout_version == 0 && !m.links.is_empty())
        })
}

fn is_default<T: Default + PartialEq>(value: &T) -> bool {
    value == &T::default()
}

#[derive(Default, Debug, Clone, Copy, Serialize, Deserialize, PartialEq, Eq)]
pub enum Alignment {
    #[default]
    Auto,
    Left,
    Center,
    Right,
}

#[derive(Debug, Clone, Copy, Serialize, Deserialize, PartialEq, Eq)]
pub enum Width {
    Px(u16),
    Percent(u8),
}

#[derive(Default, Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(default)]
pub struct Frame {
    #[serde(skip_serializing_if = "is_default")]
    pub align: Alignment,
    #[serde(skip_serializing_if = "is_default")]
    pub placement: Alignment,
    #[serde(skip_serializing_if = "is_default")]
    pub fit: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub width: Option<Width>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_width: Option<Width>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub background: Option<[u8; 3]>,
    #[serde(skip_serializing_if = "is_default")]
    pub padding: [u16; 4],
    #[serde(skip_serializing_if = "is_default")]
    pub radius: u16,
    #[serde(skip_serializing_if = "is_default")]
    pub quote: bool,
    #[serde(skip_serializing_if = "is_default")]
    pub cited: bool,
    #[serde(skip_serializing_if = "is_default")]
    pub border: [u8; 4],
    #[serde(skip_serializing_if = "Option::is_none")]
    pub border_color: Option<[u8; 3]>,
}

impl Frame {
    fn transparent(&self) -> bool {
        // Text and pictures already inherit alignment from their parent.
        matches!(self.width, None | Some(Width::Percent(100)))
            && *self
                == Self {
                    align: self.align,
                    width: self.width,
                    ..Self::default()
                }
    }
}

#[derive(Default, Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(default)]
pub struct Font {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub color: Option<[u8; 3]>,
    pub size: u16,
    #[serde(skip_serializing_if = "is_default")]
    pub line: u16,
    #[serde(skip_serializing_if = "is_default")]
    pub bold: bool,
    #[serde(skip_serializing_if = "is_default")]
    pub italic: bool,
    #[serde(skip_serializing_if = "is_default")]
    pub underline: bool,
    #[serde(skip_serializing_if = "is_default")]
    pub mono: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub link: Option<String>,
}

impl Font {
    pub fn line_height(&self) -> f32 {
        let size = self.size as f32;
        if self.line == 0 {
            size * 1.5
        } else {
            (self.line as f32).max(size * 1.16)
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Run {
    pub text: String,
    pub font: Font,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub enum Content {
    Column(Vec<Block>),
    Row(Vec<Block>),
    Text(Vec<Run>),
    Picture(usize, Option<String>),
    Rule,
    Space(u16),
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Block {
    #[serde(default, skip_serializing_if = "is_default")]
    pub frame: Frame,
    pub content: Content,
}

#[derive(Default)]
struct Flow {
    blocks: Vec<Block>,
    runs: Vec<Run>,
    space: bool,
    blank_line: bool,
}

impl Flow {
    fn text(&mut self, raw: &str, style: &Style) {
        let mut text = String::new();
        if style.pre {
            text.push_str(raw);
        } else {
            for c in raw.chars() {
                if c == '\u{a0}' && self.runs.is_empty() && text.is_empty() {
                    self.blank_line = true;
                } else if c.is_ascii_whitespace() {
                    self.space = !self.runs.is_empty() || !text.is_empty();
                } else {
                    if self.space {
                        text.push(' ');
                    }
                    self.space = false;
                    text.push(c);
                }
            }
        }
        if text.is_empty() {
            return;
        }
        if let Some(last) = self.runs.last_mut().filter(|run| run.font == style.font) {
            last.text.push_str(&text);
        } else {
            self.runs.push(Run {
                text,
                font: style.font.clone(),
            });
        }
    }

    fn flush(&mut self, align: Alignment) {
        self.space = false;
        self.blank_line = false;
        if !self.runs.is_empty() {
            self.blocks.push(Block {
                frame: Frame {
                    align,
                    ..Frame::default()
                },
                content: Content::Text(std::mem::take(&mut self.runs)),
            });
        }
    }

    fn group(&mut self, style: Style, children: Vec<Block>, cell: bool) {
        let content = if children.is_empty() {
            if style.frame.border != [0; 4] && style.height.is_none() {
                Content::Rule
            } else if cell || style.height.is_some() {
                Content::Space(style.height.unwrap_or(0).min(80))
            } else {
                return;
            }
        } else if style.row {
            Content::Row(children)
        } else {
            Content::Column(children)
        };
        self.blocks.push(Block {
            frame: style.frame,
            content,
        });
    }
}

// Presentation tables often add four DOM levels for a single cell, including
// the implicit tbody. Only containers with a visual effect need a cached box.
enum Boundary {
    Inline,
    Flat,
    Group { outer: Flow, cell: bool },
}

struct Parser<'a> {
    css: Sheet,
    ids: &'a HashMap<String, usize>,
    files: &'a mut Vec<File>,
    images: Vec<InlineImage>,
    embedded: usize,
    budget: usize,
}

impl Parser<'_> {
    fn image(&mut self, el: ElementRef<'_>, style: Style, flow: &mut Flow) {
        let width = match style.frame.width {
            Some(Width::Px(w)) => Some(u32::from(w)),
            _ => None,
        };
        if width == Some(0)
            || width == Some(1) && style.height == Some(1)
            || self.images.len() >= 100
        {
            return;
        }
        let src = el.attr("src").unwrap_or_default().trim();
        let source = if let Some(id) = src.strip_prefix("cid:") {
            self.ids
                .get(id.trim_matches(['<', '>']))
                .copied()
                .map(ImageSource::Part)
        } else if src.starts_with("data:") && self.embedded + src.len() <= 12 * 1024 * 1024 {
            data_image(src).map(|file| {
                self.embedded += src.len();
                self.files.push(file);
                ImageSource::Part(self.files.len() - 1)
            })
        } else if src.len() <= 8192 && src.starts_with("https://") && web_url(src) {
            Some(ImageSource::Remote(src.into()))
        } else {
            None
        };
        let alt = el
            .attr("alt")
            .unwrap_or_default()
            .split_whitespace()
            .collect::<Vec<_>>()
            .join(" ");
        let Some(source) = source else {
            flow.text(&alt, &style);
            return;
        };
        let index = self.images.len();
        self.images.push(InlineImage {
            line: 0,
            source,
            alt,
            width,
        });
        flow.blocks.push(Block {
            frame: style.frame,
            content: Content::Picture(index, style.font.link),
        });
    }

    fn parse(&mut self, body: ElementRef<'_>, root: Style) -> Option<Vec<Block>> {
        // Walk the sender's DOM on the heap. Bound the depth of the resulting
        // Rune/JSON tree separately so it can always be read back from cache.
        const MAX_BOXES: usize = 24;
        let mut depth = 0;
        let mut flow = Flow::default();
        let mut stack = vec![(body, body.children(), root, 0, Boundary::Flat)];
        while let Some((parent, children, current, ordinal, _)) = stack.last_mut() {
            let Some(child) = children.next() else {
                let (el, _, style, _, boundary) = stack.pop()?;
                if !matches!(boundary, Boundary::Inline) {
                    // Keep paragraphs containing only &nbsp; as one blank line.
                    // Do not expand empty table cells or HTML indentation.
                    if flow.blank_line
                        && flow.runs.is_empty()
                        && matches!(el.value().name(), "p" | "div")
                    {
                        flow.blocks.push(Block {
                            frame: Frame::default(),
                            content: Content::Space(style.font.line_height().round() as u16),
                        });
                    }
                    flow.flush(style.frame.align);
                }
                if let Boundary::Group { mut outer, cell } = boundary {
                    depth -= 1;
                    outer.group(style, flow.blocks, cell);
                    flow = outer;
                }
                continue;
            };
            self.budget = self.budget.checked_sub(1)?;
            if let Some(text) = child.value().as_text() {
                flow.text(text, current);
                continue;
            }
            let Some(el) = ElementRef::wrap(child) else {
                continue;
            };
            let tag = el.value().name();
            if matches!(
                tag,
                "head"
                    | "style"
                    | "script"
                    | "template"
                    | "noscript"
                    | "iframe"
                    | "object"
                    | "embed"
                    | "svg"
                    | "canvas"
                    | "video"
                    | "audio"
                    | "input"
                    | "select"
                    | "textarea"
            ) {
                continue;
            }
            let style = current.child(el, &self.css);
            if style.hidden {
                continue;
            }
            let block = matches!(
                tag,
                "address"
                    | "article"
                    | "aside"
                    | "section"
                    | "header"
                    | "footer"
                    | "main"
                    | "center"
                    | "blockquote"
                    | "div"
                    | "p"
                    | "hr"
                    | "br"
                    | "li"
                    | "ul"
                    | "ol"
                    | "table"
                    | "tr"
                    | "td"
                    | "th"
                    | "caption"
                    | "pre"
                    | "h1"
                    | "h2"
                    | "h3"
                    | "h4"
                    | "h5"
                    | "h6"
                    | "img"
            ) || style.block
                || style.row
                || style.frame.background.is_some()
                || current.row;
            if !block {
                stack.push((el, el.children(), style, 0, Boundary::Inline));
                continue;
            }
            let empty = flow.runs.is_empty();
            flow.flush(current.frame.align);
            match tag {
                "br" if !empty => (),
                "br" => flow.blocks.push(Block {
                    frame: style.frame,
                    content: Content::Space(style.font.line_height().round() as u16),
                }),
                "hr" => flow.blocks.push(Block {
                    frame: style.frame,
                    content: Content::Rule,
                }),
                "img" => self.image(el, style, &mut flow),
                _ => {
                    let transparent = !current.row
                        && !style.row
                        && style.height.is_none()
                        && style.frame.transparent();
                    let boundary = if transparent || depth >= MAX_BOXES {
                        Boundary::Flat
                    } else {
                        depth += 1;
                        Boundary::Group {
                            outer: std::mem::take(&mut flow),
                            cell: current.row,
                        }
                    };
                    if tag == "li" {
                        *ordinal += 1;
                        let mark = if parent.value().name() == "ol" {
                            format!("{ordinal}. ")
                        } else {
                            "• ".into()
                        };
                        flow.text(&mark, &style);
                    }
                    stack.push((el, el.children(), style, 0, boundary));
                }
            }
        }
        Some(flow.blocks)
    }
}

fn plain(blocks: &[Block], images: &mut [InlineImage], lines: &mut Vec<String>, depth: usize) {
    for b in blocks {
        let prefix = || "> ".repeat(depth.min(8));
        match &b.content {
            Content::Column(children) | Content::Row(children) => {
                plain(children, images, lines, depth + usize::from(b.frame.quote));
            }
            Content::Text(runs) => {
                let text = runs.iter().map(|r| r.text.as_str()).collect::<String>();
                lines.extend(text.lines().map(|line| format!("{}{line}", prefix())));
            }
            Content::Picture(i, _) => {
                images[*i].line = lines.len();
                lines.push(format!("{}{}", prefix(), images[*i].alt));
            }
            _ => (),
        }
    }
}

pub fn decode(html: &str, ids: &HashMap<String, usize>, m: &mut Letter) {
    m.inline = Some(Vec::new());
    m.layout = Some(Default::default());
    m.layout_version = VERSION;
    if html.is_empty()
        || html.len() > 16 * 1024 * 1024
        || html.matches('<').take(30001).count() > 30000
    {
        return;
    }
    let doc = Html::parse_document(html);
    let Some(body) = doc.select(&Selector::parse("body").unwrap()).next() else {
        return;
    };
    let original = m.files.len();
    let mut parser = Parser {
        css: Sheet::read(&doc),
        ids,
        files: &mut m.files,
        images: Vec::new(),
        embedded: 0,
        budget: 12000,
    };
    let mut root = Style::default();
    root.font.size = 15;
    let style = root.child(body, &parser.css);
    let frame = style.frame.clone();
    let Some(mut blocks) = parser.parse(body, style) else {
        parser.files.truncate(original);
        return;
    };
    let mut lines = vec![];
    plain(&blocks, &mut parser.images, &mut lines, 0);
    if lines.is_empty() {
        return;
    }
    if m.body.is_empty() {
        m.body = lines.join("\n");
    }
    m.inline = Some(parser.images);
    if frame != Frame::default() {
        blocks = vec![Block {
            frame,
            content: Content::Column(blocks),
        }];
    }
    m.layout = Some(blocks.into());
}
