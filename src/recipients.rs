use crate::{
    mime,
    state::{Editor, State},
};
use rune::{Key, TextEdit, Tx};
use std::ops::Range;

#[derive(Default)]
pub struct Recipients {
    contacts: Option<Vec<(String, String)>>,
    pub field: Option<&'static str>,
    pub query: String,
    pub options: Vec<(String, String)>,
    pub selected: usize,
}

impl Editor {
    fn address_field(&mut self, name: &str) -> &mut TextEdit {
        match name {
            "To" => &mut self.to,
            "Cc" => &mut self.cc,
            "Bcc" => &mut self.bcc,
            _ => unreachable!(),
        }
    }
}

// A comma inside a quoted display name is part of the recipient.
fn token(edit: &TextEdit) -> Range<usize> {
    let caret = edit.range().0;
    let mut start = 0;
    let mut end = edit.text.len();
    let mut quoted = false;
    let mut escaped = false;
    for (i, c) in edit.text.char_indices() {
        if escaped {
            escaped = false;
        } else if quoted && c == '\\' {
            escaped = true;
        } else if c == '"' {
            quoted = !quoted;
        } else if !quoted && matches!(c, ',' | ';') {
            if i >= caret {
                end = i;
                break;
            }
            start = i + 1;
        }
    }
    let text = &edit.text[start..end];
    start = end - text.trim_start().len();
    start..start + text.trim().len()
}

impl State {
    pub fn update_recipients(&mut self, name: &'static str) {
        self.editor.recipients.field = None;
        let edit = self.editor.address_field(name);
        let range = token(edit);
        let query = edit.text[range.clone()].to_lowercase();
        if query.is_empty() {
            return;
        }
        let mut used = Vec::new();
        for (key, field) in [
            ("To", &self.editor.to),
            ("Cc", &self.editor.cc),
            ("Bcc", &self.editor.bcc),
        ] {
            if key == name {
                used.extend(mime::addresses(&field.text[..range.start]));
                used.extend(mime::addresses(&field.text[range.end..]));
            } else if !field.text.is_empty() {
                used.extend(mime::addresses(&field.text));
            }
        }
        if self.editor.recipients.contacts.is_none() {
            self.editor.recipients.contacts = Some(self.contacts(true));
        }
        let menu = &mut self.editor.recipients;
        let contacts = menu.contacts.as_ref().unwrap();
        menu.options.clear();
        menu.selected = 0;
        menu.query = query;
        for prefix in [true, false] {
            for (display, email) in contacts {
                if email == &menu.query || used.contains(email) {
                    continue;
                }
                let display_lower = display.to_lowercase();
                let starts =
                    email.starts_with(&menu.query) || display_lower.starts_with(&menu.query);
                if starts == prefix
                    && (starts
                        || email.contains(&menu.query)
                        || display_lower.contains(&menu.query))
                {
                    menu.options.push((display.clone(), email.clone()));
                    menu.field = Some(name);
                    if menu.options.len() == 5 {
                        return;
                    }
                }
            }
        }
    }

    pub fn accept_recipient(&mut self, index: usize) {
        let menu = &mut self.editor.recipients;
        let Some(name) = menu.field.take() else {
            return;
        };
        let Some((_, address)) = menu.options.get(index) else {
            return;
        };
        let address = address.clone();
        let query = menu.query.clone();
        let edit = self.editor.address_field(name);
        let range = token(edit);
        if edit.text[range.clone()].to_lowercase() == query {
            edit.set_selection(range.start, range.end);
            edit.insert(&address);
            self.dirty();
        }
    }

    pub fn recipient_key(&mut self, key: &Key, tx: &Tx) -> bool {
        let menu = &mut self.editor.recipients;
        if menu.field.is_none() || menu.field != tx.focused() {
            return false;
        }
        let count = menu.options.len();
        let index = menu.selected;
        match key {
            Key::Escape => menu.field = None,
            Key::Up => menu.selected = (index + count - 1) % count,
            Key::Down => menu.selected = (index + 1) % count,
            Key::Enter => self.accept_recipient(index),
            Key::Tab if self.mail.autocomplete => self.accept_recipient(index),
            Key::Left | Key::Right => {
                menu.field = None;
                return false;
            }
            _ => return false,
        }
        true
    }
}
