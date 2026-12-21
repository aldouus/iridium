use super::*;
use chrono::{Days, Local, NaiveDate, NaiveDateTime, TimeZone};
use ical::{IcalParser, property::Property};

pub fn calendar_part(mime: &str, name: &str) -> bool {
    matches!(
        mime,
        "text/calendar" | "application/ics" | "application/icalendar" | "text/x-vcalendar"
    ) || name.to_ascii_lowercase().ends_with(".ics")
}

fn property<'a>(props: &'a [Property], name: &str) -> Option<&'a Property> {
    props.iter().find(|p| p.name.eq_ignore_ascii_case(name))
}

fn value<'a>(props: &'a [Property], name: &str) -> &'a str {
    property(props, name)
        .and_then(|p| p.value.as_deref())
        .unwrap_or("")
        .trim()
}

fn param<'a>(p: &'a Property, name: &str) -> &'a str {
    p.params
        .iter()
        .flatten()
        .find(|(key, _)| key.eq_ignore_ascii_case(name))
        .and_then(|(_, values)| values.first())
        .map_or("", String::as_str)
}

fn unescape(raw: &str) -> String {
    let mut out = String::new();
    let mut chars = raw.chars();
    while let Some(c) = chars.next() {
        if c == '\\' {
            match chars.next() {
                Some('n' | 'N') => out.push('\n'),
                Some(other) => out.push(other),
                None => out.push(c),
            }
        } else {
            out.push(c);
        }
    }
    out
}

fn time(p: &Property, zone: &str) -> Option<i64> {
    let raw = p.value.as_deref()?.trim();
    if raw.len() == 8 {
        let date = NaiveDate::parse_from_str(raw, "%Y%m%d").ok()?;
        return Some(
            Local
                .from_local_datetime(&date.and_time(chrono::NaiveTime::MIN))
                .earliest()?
                .timestamp(),
        );
    }
    let local = raw.trim_end_matches('Z');
    let dt = NaiveDateTime::parse_from_str(local, "%Y%m%dT%H%M%S")
        .or_else(|_| NaiveDateTime::parse_from_str(local, "%Y%m%dT%H%M"))
        .ok()?;
    if raw.ends_with('Z') {
        return Some(dt.and_utc().timestamp());
    }
    let name = match param(p, "TZID") {
        "" => zone,
        id => id,
    };
    // Common TZIDs from Outlook are Windows names. Never guess the offset of an
    // unknown named zone. Leave that invitation available as the original file.
    let name = match name.trim_start_matches('/') {
        "" => return Some(Local.from_local_datetime(&dt).earliest()?.timestamp()),
        "Eastern Standard Time" => "America/New_York",
        "Central Standard Time" => "America/Chicago",
        "Mountain Standard Time" => "America/Denver",
        "Pacific Standard Time" => "America/Los_Angeles",
        "GMT Standard Time" => "Europe/London",
        "W. Europe Standard Time" => "Europe/Berlin",
        "India Standard Time" => "Asia/Kolkata",
        name => name,
    };
    let tz: chrono_tz::Tz = name.parse().ok()?;
    Some(tz.from_local_datetime(&dt).earliest()?.timestamp())
}

fn duration(input: &str) -> Option<i64> {
    let mut total = 0i64;
    let mut number = 0i64;
    for c in input.strip_prefix('P')?.chars() {
        if let Some(digit) = c.to_digit(10) {
            number = number.checked_mul(10)?.checked_add(i64::from(digit))?;
        } else if c != 'T' {
            let seconds = match c {
                'W' => 604800,
                'D' => 86400,
                'H' => 3600,
                'M' => 60,
                'S' => 1,
                _ => return None,
            };
            total = total.checked_add(number.checked_mul(seconds)?)?;
            number = 0;
        }
    }
    (1..=366 * 86400).contains(&total).then_some(total)
}

fn guest(p: &Property) -> Option<Guest> {
    let address = p.value.as_deref()?.trim();
    let email = if address
        .get(..7)
        .is_some_and(|v| v.eq_ignore_ascii_case("mailto:"))
    {
        &address[7..]
    } else {
        address
    };
    if !email.contains('@') {
        return None;
    }
    Some(Guest {
        name: unescape(param(p, "CN")),
        email: email.into(),
        optional: param(p, "ROLE").eq_ignore_ascii_case("OPT-PARTICIPANT"),
        organizer: p.name.eq_ignore_ascii_case("ORGANIZER"),
        response: param(p, "PARTSTAT").to_ascii_lowercase(),
        ..Guest::default()
    })
}

fn parse(
    props: &[Property],
    calendar: &[Property],
    ids: &HashMap<String, usize>,
) -> Option<Invitation> {
    let dt = property(props, "DTSTART").or_else(|| property(props, "RECURRENCE-ID"))?;
    let zone = value(calendar, "X-WR-TIMEZONE");
    let all_day = dt.value.as_ref()?.trim().len() == 8;
    let start = time(dt, zone)?;
    let end = if let Some(end) = property(props, "DTEND") {
        time(
            end,
            if param(dt, "TZID").is_empty() {
                zone
            } else {
                param(dt, "TZID")
            },
        )?
    } else if all_day {
        let days = duration(value(props, "DURATION")).unwrap_or(86400) / 86400;
        Local
            .timestamp_opt(start, 0)
            .single()?
            .checked_add_days(Days::new(days as u64))?
            .timestamp()
    } else {
        start + duration(value(props, "DURATION")).unwrap_or(3600)
    };
    if end < start {
        return None;
    }
    let mut guests: Vec<_> = props
        .iter()
        .filter(|p| p.name.eq_ignore_ascii_case("ATTENDEE"))
        .filter_map(guest)
        .take(200)
        .collect();
    if let Some(organizer) = property(props, "ORGANIZER").and_then(guest) {
        if let Some(g) = guests
            .iter_mut()
            .find(|g| g.email.eq_ignore_ascii_case(&organizer.email))
        {
            g.organizer = true;
        } else {
            guests.push(organizer);
        }
    }
    let place = unescape(value(props, "LOCATION"));
    let raw = unescape(value(props, "DESCRIPTION"));
    let html = if raw.is_empty() {
        unescape(value(props, "X-ALT-DESC"))
    } else {
        raw
    };
    let description = if html.contains("</") || html.contains("<br") {
        html_to_text(&html)
    } else {
        html.clone()
    };
    let extra = anchor_urls(&html, &description);
    let url = value(props, "URL");
    let meeting = [
        "CONFERENCE",
        "X-GOOGLE-CONFERENCE",
        "X-MICROSOFT-SKYPETEAMSMEETINGURL",
    ]
    .into_iter()
    .map(|name| value(props, name))
    .find(|u| u.starts_with("https://") && web_url(u))
    .or_else(|| {
        links(&place)
            .chain(links(&description))
            .chain(extra.iter().map(String::as_str))
            .chain([url])
            .find(|u| web_url(u) && meeting_url(u))
    })
    .unwrap_or_default()
    .into();
    let image = value(props, "IMAGE");
    let cover = if let Some(cid) = image.strip_prefix("cid:") {
        ids.get(cid.trim_matches(['<', '>']))
            .copied()
            .map(ImageSource::Part)
    } else if image.len() <= 8192 && image.starts_with("https://") && web_url(image) {
        Some(ImageSource::Remote(image.into()))
    } else {
        None
    };
    Some(Invitation {
        event: Event {
            ical_uid: value(props, "UID").into(),
            title: unescape(value(props, "SUMMARY")),
            guests,
            start,
            end,
            all_day,
            place,
            meeting,
            description,
            url: if web_url(url) {
                url.into()
            } else {
                String::new()
            },
            ..Event::default()
        },
        cancelled: value(calendar, "METHOD").eq_ignore_ascii_case("CANCEL")
            || matches!(
                value(props, "STATUS").to_ascii_uppercase().as_str(),
                "CANCELLED" | "CANCELED"
            ),
        cover,
        parts: vec![],
    })
}

pub fn invitations(message: &Letter, ids: &HashMap<String, usize>) -> Vec<Invitation> {
    let mut invites = Vec::<Invitation>::new();
    for (index, file) in message
        .files
        .iter()
        .enumerate()
        .filter(|(_, f)| calendar_part(&f.mime, &f.name))
        .take(12)
    {
        if file.data.is_empty() || file.data.len() > 1_400_000 {
            continue;
        }
        let Ok(bytes) = B64.decode(file.data.as_bytes()) else {
            continue;
        };
        let Ok(raw) = std::str::from_utf8(&bytes) else {
            continue;
        };
        let Some(Ok(calendar)) =
            IcalParser::new(raw.trim_start_matches('\u{feff}').as_bytes()).next()
        else {
            continue;
        };
        // Keep bulk calendar exports downloadable rather than creating hundreds of cards.
        if calendar.events.len() > 8 {
            continue;
        }
        for item in calendar.events {
            let Some(mut invite) = parse(&item.properties, &calendar.properties, ids) else {
                continue;
            };
            if invite.event.title.is_empty() {
                invite.event.title.clone_from(&message.subject);
            }
            // Gmail may include the same event as both an alternative and a named file.
            if let Some(prev) = invites
                .iter_mut()
                .find(|other| other.event.same_occurrence(&invite.event))
            {
                prev.cancelled |= invite.cancelled;
                prev.parts.push(index);
            } else {
                invite.parts.push(index);
                invites.push(invite);
            }
        }
    }
    invites
}
