//! Locate quoted replies in the display copy. Keep the message intact for
//! search, forwarding and the full view behind the ellipsis.
use super::*;
use std::ops::Range;

#[derive(Clone, Copy, PartialEq, Eq)]
pub(super) enum Part {
    Space,
    Body,
    On,
    Attribution,
    Wrote,
    Quote,
    Cited,
    Original,
    From,
    Sent,
    Subject,
    Forward,
    Signature,
}

use Part::*;

pub(super) fn classify(text: &str) -> Part {
    let text = text.trim();
    if text.is_empty() {
        return Space;
    }
    if text.starts_with('>') {
        return Quote;
    }
    if text == "--" {
        return Signature;
    }
    let starts = |prefix: &str| {
        text.get(..prefix.len())
            .is_some_and(|v| v.eq_ignore_ascii_case(prefix))
    };
    let marker = text.trim_matches('-').trim();
    if marker.eq_ignore_ascii_case("Forwarded message")
        || marker.eq_ignore_ascii_case("Forwarded message:")
        || starts("Begin forwarded message:")
    {
        Forward
    } else if text.starts_with("---") && marker.eq_ignore_ascii_case("Original Message") {
        Original
    } else if starts("From:") {
        From
    } else if starts("Sent:") || starts("Date:") {
        Sent
    } else if starts("Subject:") {
        Subject
    } else if let Some((before, word)) = text.split_at_checked(text.len().saturating_sub(6))
        && word.eq_ignore_ascii_case("wrote:")
        && (before.is_empty() || before.ends_with(char::is_whitespace) || before.ends_with('>'))
    {
        if starts("On ") { Attribution } else { Wrote }
    } else if starts("On ") {
        On
    } else {
        Body
    }
}

// Each part is a plain-text line or an HTML block. A nested blockquote
// counts as one part, regardless of the number of messages inside it.
pub(super) fn range(parts: &[Part], reply: bool) -> Option<Range<usize>> {
    let next = |start: usize| {
        (start..parts.len())
            .find(|&i| parts[i] != Space)
            .unwrap_or(parts.len())
    };
    let mut skip = 0;
    for (i, part) in parts.iter().enumerate() {
        if i < skip {
            continue;
        }
        let mut start = i;
        let mut end = match part {
            Forward => return None,
            Original if reply => parts.len(),
            From if reply
                && parts.get(next(i + 1)) == Some(&Sent)
                && parts[i..].iter().take(12).any(|p| *p == Subject) =>
            {
                parts.len()
            }
            Attribution | Wrote => {
                // Mail clients wrap long attribution lines before the address or "wrote:".
                if *part == Wrote
                    && let Some(on) = (i.saturating_sub(4)..i)
                        .rev()
                        .take_while(|&j| matches!(parts[j], On | Body))
                        .find(|&j| parts[j] == On)
                {
                    start = on;
                }
                let j = next(i + 1);
                if matches!(parts.get(j), Some(Quote | Cited)) {
                    j
                } else if reply && j < parts.len() && (*part == Attribution || start < i) {
                    parts.len()
                } else {
                    continue;
                }
            }
            Cited => i,
            Quote if reply => i,
            _ => continue,
        };
        // Preserve any text outside the quote, including a signature placed
        // after the quoted conversation or a new answer below it.
        while matches!(parts.get(end), Some(Quote | Cited | Space)) {
            end += 1;
        }
        if *part == Quote && end < parts.len() && parts[end] != Signature {
            skip = end;
            continue;
        }
        while start > 0 && parts[start - 1] == Space {
            start -= 1;
        }
        // Never replace the entire email with an ellipsis.
        return (start > 0 || end < parts.len()).then_some(start..end);
    }
    None
}

pub(super) fn plain_range(body: &str, reply: bool) -> Option<Range<usize>> {
    let parts = body.split('\n').map(classify).collect::<Vec<_>>();
    range(&parts, reply)
}

pub(super) fn toggle(index: usize, open: bool, l: Layout) -> El {
    let name = if open {
        "Hide quoted text"
    } else {
        "Show quoted text"
    };
    let dot = || el().size(2.5, 2.5).radius(1.25).fill(l.p.soft);
    row().w_full().child(
        button(&format!("quoted-text-{index}"), name, l.p)
            .help(name)
            .size(
                if l.touch { 40. } else { 26. },
                if l.touch { 32. } else { 18. },
            )
            .gap(3.)
            .child(dot())
            .child(dot())
            .child(dot())
            .child(spacer())
            .on_press(move |s: &mut State| {
                s.message = index;
                if !s.revealed_history.insert(index) {
                    s.revealed_history.remove(&index);
                }
            }),
    )
}

#[cfg(test)]
mod tests {
    use super::plain_range;
    #[cfg(target_arch = "wasm32")]
    use wasm_bindgen_test::wasm_bindgen_test as test;

    #[test]
    fn quoted_history_finds_boundaries_without_hiding_original_prose() {
        for (body, expected) in [
            (
                "Sounds good.\r\n\r\nOn Tue, Nov 3 at 10:30 AM,\r\nAlex <alex@example.org>\r\nwrote:\r\n> First\r\n>> Older\r\n\r\n-- \r\nSam",
                Some(1..8),
            ),
            (
                "On Tuesday works.\nOn Tuesday, Alex wrote:\n> Can we meet?\nYes.",
                Some(1..3),
            ),
            ("Thank you!\n\n> First\n> > Older\n", Some(1..5)),
            (
                "My answer\n\n-----Original Message-----\nFrom: Alex\nEarlier answer",
                Some(1..5),
            ),
            (
                "New reply\nFrom: Alex\nSent: Monday\nTo: Sam\nSubject: Hello\nEarlier reply",
                Some(1..6),
            ),
            (
                "New reply\nOn Tuesday, Alex wrote:\nEarlier reply\nOn Monday, Sam wrote:\nOldest reply",
                Some(1..5),
            ),
            ("My review\nHere is what I wrote:\nA new draft", None),
            ("A quotation\n> First line\n> Second line\nMy comment", None),
            ("On Tuesday, Sam wrote:\n> Only content", None),
            (
                "My note\nBegin forwarded message:\nFrom: Alex\nDate: Monday\nSubject: Hello\n> Quoted",
                None,
            ),
            ("From: the new office\nTo: the train station", None),
        ] {
            assert_eq!(plain_range(body, true), expected, "{body}");
        }
        assert_eq!(plain_range("A passage\n> From a book", false), None);
    }
}
