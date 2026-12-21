//! The web host and the mail client accept the same account-scoped paths.
use percent_encoding::{AsciiSet, NON_ALPHANUMERIC, percent_decode_str, utf8_percent_encode};

const SEGMENT: &AsciiSet = &NON_ALPHANUMERIC
    .remove(b'-')
    .remove(b'_')
    .remove(b'.')
    .remove(b'~')
    .remove(b'@');

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct MailRoute {
    pub email: String,
    pub query: Option<String>,
    pub thread: Option<String>,
}

impl MailRoute {
    pub fn path(&self) -> String {
        let mut path = format!("/{}", utf8_percent_encode(&self.email, SEGMENT));
        if let Some(q) = &self.query {
            path.push_str("/search/");
            // Browsers normalize dot segments, even percent-encoded dots.
            if matches!(q.as_str(), "." | "..") {
                path.push_str("%20");
            }
            path.extend(utf8_percent_encode(q, SEGMENT));
        }
        if let Some(id) = &self.thread {
            path.push_str("/thread/");
            path.extend(utf8_percent_encode(id, SEGMENT));
        }
        path
    }

    pub fn parse(path: &str) -> Option<Self> {
        let mut parts = path.strip_prefix('/')?.split_terminator('/');
        let email = segment(parts.next()?)?;
        let (name, domain) = email.split_once('@')?;
        if name.is_empty()
            || domain.is_empty()
            || domain.contains('@')
            || email.contains(['/', '\\'])
            || email.contains(char::is_whitespace)
        {
            return None;
        }
        let mut section = parts.next();
        let query = if section == Some("search") {
            let query = segment(parts.next()?)?;
            section = parts.next();
            let query = query.trim();
            if query.is_empty() {
                return None;
            }
            Some(query.to_owned())
        } else {
            None
        };
        let thread = if section == Some("thread") {
            let id = segment(parts.next()?)?;
            if id.len() > 128
                || !id
                    .bytes()
                    .all(|b| b.is_ascii_alphanumeric() || matches!(b, b'-' | b'_'))
            {
                return None;
            }
            Some(id)
        } else if section.is_none() {
            None
        } else {
            return None;
        };
        parts.next().is_none().then_some(Self {
            email,
            query,
            thread,
        })
    }
}

fn segment(raw: &str) -> Option<String> {
    if raw.is_empty()
        || raw.as_bytes().iter().enumerate().any(|(i, &b)| {
            b == b'%'
                && !raw
                    .as_bytes()
                    .get(i + 1..i + 3)
                    .is_some_and(|s| s.iter().all(u8::is_ascii_hexdigit))
        })
    {
        return None;
    }
    let value = percent_decode_str(raw).decode_utf8().ok()?;
    (!value.contains(char::is_control)).then(|| value.into_owned())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn account_search_and_reader_paths_round_trip() {
        for path in [
            "/sam@example.org",
            "/sam@example.org/thread/1a284019c0a6cdc2",
            "/sam@example.org/search/luma",
            "/sam@example.org/search/luma/thread/1a27c85016067373",
        ] {
            let route = MailRoute::parse(path).unwrap();
            assert_eq!(route.path(), path);
            assert_eq!(MailRoute::parse(&format!("{path}/")).unwrap(), route);
        }
        for q in [
            "from:a+b@example.org OR subject:\"R&D / 50%? #1\"",
            "a/thread/b",
            "旅行",
            "%2F",
            ".",
            "..",
        ] {
            let route = MailRoute {
                email: "sam+mail@example.org".into(),
                query: Some(q.into()),
                thread: Some("ad37".into()),
            };
            let path = route.path();
            assert_eq!(path.matches('/').count(), 5);
            assert_eq!(MailRoute::parse(&path), Some(route));
        }
    }

    #[test]
    fn reject_non_mail_paths_and_malformed_segments() {
        for path in [
            "/",
            "/session",
            "/iridium.js",
            "/accounts/id",
            "//sam@example.org",
            "/a@b/search/",
            "/a@b/search/%00",
            "/a@b/search/%ff",
            "/a@b/search/%xy",
            "/a@b/thread/",
            "/a@b/thread/..",
            "/a@b/thread/a%2Fb",
            "/a@b/thread/a?b",
            "/a@b/search/test/thread/a/extra",
        ] {
            assert!(MailRoute::parse(path).is_none(), "{path}");
        }
    }
}
