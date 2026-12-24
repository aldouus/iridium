use super::{Command, Intent, Panel, Screen, State, Tx, Value, json, now};

// A confirmation is valid only while the corresponding picker and message
// are still active. A reminder must never turn into a scheduled send.
fn target(s: &State) -> String {
    if let Some((job, _)) = &s.scheduled {
        format!("reschedule:{}", job.id)
    } else if s.screen == Screen::Compose {
        format!("{:?}:{}", s.panel, s.editor.source.local_id)
    } else {
        format!("reminder:{}", s.current().map_or("", |t| &t.id))
    }
}

fn current(s: &State) -> Option<(i64, bool)> {
    if s.panel == Panel::Schedule {
        s.scheduled
            .as_ref()
            .map(|(job, _)| (job.due, job.cancel_on_reply))
    } else if s.screen == Screen::Compose {
        s.editor.source.reminder
    } else {
        let thread = s.current()?;
        s.mail
            .features
            .jobs
            .iter()
            .find(|j| j.kind == "reminder" && j.state == "pending" && j.thread == thread.id)
            .map(|job| (job.due, job.cancel_on_reply))
    }
}

pub(super) fn snapshot(s: &State) -> Value {
    let existing = current(s);
    let presets: Vec<_> = s
        .schedule_options()
        .map(|(title, due)| json!({"title": title, "due": due}))
        .collect();
    json!({
        "id": target(s), "presets": presets, "due": existing.map(|(due, _)| due),
        "phrase": s.input.text, "parsed": crate::mail::when(&s.input.text),
        "reminder": s.panel == Panel::Remind,
        "canChoose": s.panel == Panel::Remind || s.schedule_has_thread(),
        "ifNoReply": existing.map_or(s.if_no_reply, |(_, mode)| mode)
    })
}

pub(super) fn apply(s: &mut State, intent: Intent, tx: &mut Tx) {
    if s.schedule_busy {
        return;
    }
    if intent.action == "back" {
        return s.back();
    }
    if intent.id != target(s) {
        return;
    }
    match intent.action.as_str() {
        "timeInput" => s.input.replace_text(intent.value),
        "removeReminder" if s.panel == Panel::Remind && current(s).is_some() => {
            s.run(Command::CancelReminder, tx)
        }
        "ifNoReply" | "regardless" => {
            let Ok(due) = intent.value.parse::<i64>() else {
                return;
            };
            if due <= now() || chrono::DateTime::from_timestamp(due, 0).is_none() {
                return s.toast("Choose a future date and time.");
            }
            s.if_no_reply = intent.action == "ifNoReply";
            s.apply_time(due, tx);
        }
        _ => (),
    }
}
