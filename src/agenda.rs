//! A temporary calendar for the message or scheduling panel. Keep the main
//! calendar's navigation, cache and current selection independent.
use crate::{
    mail::*,
    state::{Panel, Screen, State},
};
use chrono::{Local, NaiveDate, NaiveTime, TimeZone};

#[derive(Default)]
pub struct Agenda {
    pub date: Option<NaiveDate>,
    pub browse: Option<(NaiveDate, NaiveDate)>,
    pub events: Vec<Event>,
    pub selected: Option<(usize, usize)>,
    pub popover: Option<Event>,
    request: Option<uuid::Uuid>,
    pub failed: bool,
}

pub struct Day<'a> {
    pub date: NaiveDate,
    pub origin: NaiveDate,
    pub start: i64,
    pub end: i64,
    pub focus: i64,
    pub invite: Option<&'a Invitation>,
}

pub fn midnight(date: NaiveDate) -> Option<i64> {
    Local
        .from_local_datetime(&date.and_time(NaiveTime::MIN))
        .earliest()
        .map(|d| d.timestamp())
}

impl State {
    pub fn reading_invite(&self) -> Option<&Invitation> {
        if self.screen != Screen::Reader {
            return None;
        }
        let t = self.current()?;
        let message = t.messages.get(self.message)?;
        let selected = self
            .agenda
            .selected
            .filter(|(i, _)| *i == self.message)
            .map_or(0, |(_, j)| j);
        message
            .invitations
            .get(selected)
            .or_else(|| message.invitations.first())
            .or_else(|| {
                t.messages
                    .iter()
                    .enumerate()
                    .rev()
                    .filter(|(i, _)| self.expanded.contains(i))
                    .find_map(|(_, m)| m.invitations.first())
            })
    }

    pub fn agenda_day(&self) -> Option<Day<'_>> {
        let (focus, invite) = match self.panel {
            Panel::Schedule | Panel::Remind => {
                let value = if self.input.text.trim().is_empty() {
                    self.choices().get(self.menu)?.0.clone()
                } else {
                    self.input.text.trim().to_owned()
                };
                let due = self.schedule_time(&value).unwrap_or_else(now);
                (due, None)
            }
            Panel::Scheduled => (self.scheduled.as_ref()?.0.due, None),
            _ => {
                let invite = self.reading_invite()?;
                (invite.event.start, Some(invite))
            }
        };
        let origin = Local.timestamp_opt(focus, 0).single()?.date_naive();
        let date = self
            .agenda
            .browse
            .filter(|(from, _)| *from == origin)
            .map_or(origin, |(_, to)| to);
        Some(Day {
            date,
            origin,
            focus,
            invite,
            start: midnight(date)?,
            end: midnight(date.succ_opt()?)?,
        })
    }

    pub fn request_day(&mut self, date: NaiveDate) {
        let Some(day) = self.agenda_day().filter(|d| d.date == date) else {
            return;
        };
        let (start, end) = (day.start, day.end);
        if self.agenda.date == Some(date) && !self.agenda.failed {
            return;
        }
        self.agenda.date = Some(date);
        self.agenda.failed = false;
        self.agenda.request = None;
        self.agenda.events.clear();
        if self.sample() || self.device.account.is_empty() {
            return;
        }
        // The user can return to the same date before the first request finishes.
        let request = uuid::Uuid::new_v4();
        self.agenda.request = Some(request);
        let api = self.api();
        self.background(
            async move { api.calendar(start, end).await },
            move |s, result, _| {
                if s.agenda.request != Some(request) {
                    return;
                }
                s.agenda.request = None;
                match result {
                    Ok(events) => s.agenda.events = events,
                    Err(_) => s.agenda.failed = true,
                }
            },
        );
    }

    pub fn day_events(&self, date: NaiveDate) -> &[Event] {
        if self.sample()
            || self.agenda.date != Some(date)
            || self.agenda.request.is_some()
            || self.agenda.failed
        {
            &self.mail.events
        } else {
            &self.agenda.events
        }
    }

    pub fn matching_event(&self, invite: &Invitation) -> Option<&Event> {
        let e = &invite.event;
        if invite.cancelled || e.ical_uid.is_empty() {
            return None;
        }
        let date = Local.timestamp_opt(e.start, 0).single()?.date_naive();
        self.day_events(date)
            .iter()
            .find(|v| !v.ical_uid.is_empty() && v.same_occurrence(e))
    }

    pub fn selected_event(&self) -> Option<&Event> {
        self.agenda
            .popover
            .as_ref()
            .or_else(|| self.mail.events.get(self.event))
    }

    pub fn save_response(&mut self, id: &str, status: &str) {
        for event in self
            .mail
            .events
            .iter_mut()
            .chain(&mut self.agenda.events)
            .chain(&mut self.agenda.popover)
            .filter(|e| e.id == id)
        {
            if let Some(g) = event.guests.iter_mut().find(|g| g.me) {
                g.response = status.into();
            }
        }
    }
}
