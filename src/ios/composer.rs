use super::{Intent, Panel, Screen, State, TextEdit, Value, json};

// Keep existing rich drafts in Rune. Replacing an attributed body with plain
// text when changing a recipient would silently strip the author's formatting.
pub(super) fn native(s: &State) -> bool {
    let body = &s.editor.body;
    body.marks().is_empty() && body.blocks().iter().all(|b| *b == rune::Block::Paragraph)
}

pub(super) fn draft(s: &State) -> Value {
    if !native(s) {
        return Value::Null;
    }
    let e = &s.editor;
    json!({
        "id": e.source.local_id, "revision": s.ios.revision, "from": e.source.from, "aliases": s.mail.aliases,
        "to": e.to.text, "cc": e.cc.text, "bcc": e.bcc.text, "subject": e.subject.text, "body": e.body.text,
        "cursor": e.body.range().0, "tracking": e.source.track, "pending": e.pending_files,
        "files": e.source.files.iter().map(|file| &file.name).collect::<Vec<_>>(),
        "field": e.recipients.field, "suggestions": e.recipients.options,
        "checkSpelling": s.mail.spellcheck, "autocorrect": s.mail.auto_correct
    })
}

pub(super) fn edit(s: &mut State, request: Intent) {
    if s.screen != Screen::Compose
        || s.panel != Panel::None
        || !native(s)
        || request.id != s.editor.source.local_id
        || request.revision <= s.ios.revision
    {
        return;
    }
    s.ios.revision = request.revision;
    let e = &mut s.editor;
    match request.action.as_str() {
        "edit" => {
            let value = request.value;
            let name = match request.field.as_str() {
                "To" => "To",
                "Cc" => "Cc",
                "Bcc" => "Bcc",
                "Subject" => "Subject",
                "Body" => "Body",
                _ => return,
            };
            let mut edit = TextEdit::new(value);
            if edit.text.is_char_boundary(request.cursor) {
                edit.set_caret(request.cursor);
            }
            match name {
                "To" => e.to = edit,
                "Cc" => e.cc = edit,
                "Bcc" => e.bcc = edit,
                "Subject" => e.subject = edit,
                _ => e.body = edit.rich().with_return_inserts_newline(true),
            }
            e.recipients.field = None;
            if matches!(name, "To" | "Cc" | "Bcc") {
                s.update_recipients(name);
            }
        }
        "caret" => {
            if e.body.text.is_char_boundary(request.cursor) {
                e.body.set_caret(request.cursor);
            }
            return;
        }
        "recipient" => {
            if let Some(index) = e
                .recipients
                .options
                .iter()
                .position(|(_, email)| *email == request.value)
            {
                s.accept_recipient(index);
            }
            return;
        }
        "from" if s.mail.aliases.contains(&request.value) => e.source.from = request.value,
        "track" => e.source.track = !e.source.track,
        "removeFile" => {
            if let Ok(index) = request.field.parse::<usize>()
                && e.source
                    .files
                    .get(index)
                    .is_some_and(|file| file.name == request.value)
            {
                e.source.files.remove(index);
            }
        }
        _ => return,
    }
    s.dirty();
}
