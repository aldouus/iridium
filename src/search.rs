use crate::state::State;
use mail_parser::MessageParser;
use std::collections::HashSet;

impl State {
    // Search uses correspondents. Compose also includes other recipients and aliases.
    pub fn contacts(&self, composing: bool) -> Vec<(String, String)> {
        let mut seen = std::collections::HashMap::<String, usize>::new();
        let mut headers = HashSet::new();
        let parser = MessageParser::default();
        let mut contacts: Vec<(String, String)> = Vec::new();
        for header in self
            .mail
            .threads
            .iter()
            .flat_map(|t| t.messages.iter().rev())
            .flat_map(|m| {
                let outgoing = m.sent || m.draft;
                let (first, second) = if outgoing {
                    (&m.to, &m.from)
                } else {
                    (&m.from, &m.to)
                };
                [first, second, &m.cc, &m.bcc]
                    .into_iter()
                    .take(if !composing {
                        1
                    } else if outgoing {
                        4
                    } else {
                        3
                    })
            })
            .map(String::as_str)
            .chain(
                self.mail
                    .aliases
                    .iter()
                    .map(String::as_str)
                    .chain([self.email()])
                    .filter(|_| composing),
            )
        {
            if header.is_empty() || header.contains(['\r', '\n']) || !headers.insert(header) {
                continue;
            }
            let source = format!("To: {header}\r\n\r\n");
            let Some(message) = parser.parse(source.as_bytes()) else {
                continue;
            };
            for person in message.to().into_iter().flat_map(|to| to.iter()) {
                let Some(address) = person.address() else {
                    continue;
                };
                let email = address.trim().to_lowercase();
                if !email.contains('@')
                    || email.contains(char::is_whitespace)
                    || (!composing
                        && (self
                            .mail
                            .aliases
                            .iter()
                            .any(|a| a.eq_ignore_ascii_case(&email))
                            || self.email().eq_ignore_ascii_case(&email)))
                {
                    continue;
                }
                if let Some(&i) = seen.get(&email) {
                    // A recent sent message may only contain the bare address.
                    if composing
                        && contacts[i].0 == email
                        && let Some(name) = person.name().filter(|s| !s.is_empty())
                    {
                        contacts[i].0 = name.to_owned();
                    }
                    continue;
                }
                seen.insert(email.clone(), contacts.len());
                let name = person.name().filter(|s| !s.is_empty()).unwrap_or_else(|| {
                    if composing {
                        &email
                    } else {
                        email.split('@').next().unwrap_or_default()
                    }
                });
                contacts.push((name.to_owned(), email));
            }
        }
        contacts
    }

    pub fn suggestions(&self) -> Vec<(&str, &str)> {
        let query = self.input.text.trim().to_lowercase();
        let contacts = self
            .search_contacts
            .iter()
            .filter(|(n, a)| {
                query.is_empty() || n.to_lowercase().contains(&query) || a.contains(&query)
            })
            .take(7)
            .map(|(n, a)| (n.as_str(), a.as_str()));
        let recent = self
            .mail
            .recent_searches
            .iter()
            .filter(|q| q.to_lowercase().contains(&query))
            .take(8)
            .map(|q| (q.as_str(), ""));
        contacts.chain(recent).collect()
    }

    // Index zero keeps Enter bound to the text in the search field.
    pub fn submit_search(&mut self, index: usize) {
        let q = if index == 0 {
            self.input.text.trim().to_owned()
        } else {
            let Some(&(title, address)) = self.suggestions().get(index - 1) else {
                return;
            };
            if address.is_empty() {
                title.to_owned()
            } else {
                format!("from:{address} OR to:{address} OR cc:{address}")
            }
        };
        if q.is_empty() {
            return;
        }
        let recent = &mut self.mail.recent_searches;
        recent.retain(|r| !r.eq_ignore_ascii_case(&q));
        recent.insert(0, q.clone());
        recent.truncate(8);
        self.dirty();
        self.search(q);
    }
}
