use crate::{
    mail::Draft,
    mime,
    state::{Panel, Screen, State},
};
use chrono::{Datelike, Local, TimeZone, Timelike};
use iridium_types::{Change, Job};

impl State {
    pub fn schedule_has_thread(&self) -> bool {
        !self
            .scheduled
            .as_ref()
            .map_or(&self.editor.source.thread, |(job, _)| &job.thread)
            .is_empty()
    }
    pub fn prepare_schedule(&mut self) {
        let (draft, mode) = match &self.scheduled {
            Some((job, d)) => (d.clone(), job.cancel_on_reply),
            None => (
                self.editor.draft(),
                self.editor.source.schedule_mode.unwrap_or(true),
            ),
        };
        self.if_no_reply = mode;
        self.smart_times.clear();
        let mut recipients = std::collections::BTreeSet::new();
        for field in [&draft.to, &draft.cc, &draft.bcc] {
            recipients.extend(mime::addresses(field));
        }
        if recipients.is_empty() {
            return;
        }
        // Bin observed activity in the user's local clock. No address leaves the device.
        let mut activity = std::collections::BTreeMap::<String, [u32; 24]>::new();
        let today = Local::now();
        let mut record = |email: String, stamp: i64, weight: u32| {
            if !recipients.contains(&email) || stamp <= 0 || stamp > today.timestamp() {
                return;
            }
            if let Some(t) = Local.timestamp_opt(stamp, 0).single() {
                let hours = activity.entry(email).or_default();
                hours[t.hour() as usize] += weight;
            }
        };
        for hit in &self.mail.features.opens {
            record(hit.recipient.to_lowercase(), hit.at, 2);
        }
        for msg in self
            .mail
            .threads
            .iter()
            .flat_map(|t| &t.messages)
            .filter(|m| !m.sent && !m.draft)
        {
            for sender in mime::addresses(&msg.from) {
                record(sender, msg.date, 1);
            }
        }
        for (address, hours) in activity {
            let Some(hour) =
                (0..24).max_by_key(|&h| 2 * hours[h] + hours[(h + 23) % 24] + hours[(h + 1) % 24])
            else {
                continue;
            };
            let mut day = today.date_naive();
            for _ in 0..5 {
                if day.weekday().number_from_monday() <= 5
                    && let Some(at) = day
                        .and_hms_opt(hour as u32, 0, 0)
                        .and_then(|t| Local.from_local_datetime(&t).earliest())
                    && at.timestamp() > today.timestamp() + 300
                {
                    self.smart_times
                        .push((format!("Smart Send · {address}"), at.timestamp()));
                    break;
                }
                day = day.succ_opt().unwrap();
            }
        }
    }

    pub fn preview_schedule(&mut self, job: Job) {
        if self.schedule_busy {
            return;
        }
        if self.sample() {
            if let Some(d) = self.mail.demo_schedules.get(&job.id) {
                self.scheduled = Some((job, d.clone()));
                self.show(Panel::Scheduled);
            }
            return;
        }
        let api = self.api();
        let id = job.id.clone();
        let folder = self.folder;
        self.schedule_busy = true;
        self.background(
            async move { api.scheduled(&id).await },
            move |s, result, _| {
                s.schedule_busy = false;
                if s.folder != folder || s.screen != Screen::List || s.panel != Panel::None {
                    return;
                }
                match result {
                    Ok(draft) => {
                        s.scheduled = Some((job, draft));
                        s.show(Panel::Scheduled);
                    }
                    Err(e) => {
                        s.toast(e.message);
                        s.refresh();
                    }
                }
            },
        );
    }

    pub fn change_schedule(&mut self, job: Job, due: Option<i64>, edit: bool) {
        if self.schedule_busy {
            return;
        }
        let op = match due {
            Some(due) => Change::Reschedule {
                id: job.id.clone(),
                due,
                cancel_on_reply: self.if_no_reply && !job.thread.is_empty(),
            },
            None => Change::RestoreScheduled { id: job.id.clone() },
        };
        let draft = if edit {
            self.scheduled.as_ref().map(|(_, d)| d.clone())
        } else {
            None
        };
        if self.sample() {
            self.finish_schedule(job, op, draft);
        } else {
            let api = self.api();
            self.schedule_busy = true;
            self.background(
                async move { api.change(&op).await.map(|_| op) },
                move |s, result, _| {
                    s.schedule_busy = false;
                    match result {
                        Ok(op) => s.finish_schedule(job, op, draft),
                        Err(_) => {
                            s.toast("The schedule change failed. Check Scheduled before you retry.")
                        }
                    }
                    s.refresh();
                },
            );
        }
    }

    fn finish_schedule(&mut self, job: Job, op: Change, draft: Option<Draft>) {
        let viewing = self.scheduled.as_ref().is_some_and(|(j, _)| j.id == job.id)
            && matches!(self.panel, Panel::Scheduled | Panel::Schedule);
        if viewing {
            self.scheduled = None;
            self.panel = Panel::None;
        }
        if let Change::Reschedule {
            due,
            cancel_on_reply,
            ..
        } = op
        {
            if let Some(j) = self.mail.features.jobs.iter_mut().find(|j| j.id == job.id) {
                j.due = due;
                j.cancel_on_reply = cancel_on_reply;
            }
            self.mail.features.jobs.sort_by_key(|j| j.due);
            self.toast("Message rescheduled.");
        } else if let Some(mut draft) = draft.filter(|_| viewing) {
            draft.schedule_mode = Some(job.cancel_on_reply);
            draft.scheduled_at = 0;
            draft.hold_until = 0;
            self.edit(draft);
            // Persist the local copy and cleanup operation together before flushing.
            self.save_edit();
            self.service(Change::ForgetRestored { id: job.id });
            self.toast("Draft restored. Choose Send later to schedule it again.");
        } else {
            if let Some(j) = self.mail.features.jobs.iter_mut().find(|j| j.id == job.id) {
                j.state = "restored".into();
            }
            self.toast("Message returned to Drafts.");
        }
        self.dirty();
    }

    pub fn restore_answered_sends(&mut self) {
        let answered: Vec<_> = self
            .mail
            .features
            .jobs
            .iter()
            .filter(|j| {
                j.kind == "send"
                    && j.state == "pending"
                    && j.cancel_on_reply
                    && self
                        .mail
                        .threads
                        .iter()
                        .any(|t| t.id == j.thread && t.replied_since(j.created))
            })
            .map(|j| j.id.clone())
            .collect();
        for id in answered {
            self.service(Change::RestoreScheduled { id });
        }
    }
}
