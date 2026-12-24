//! Resolve reminder and send times on the device, in its local time zone.
use chrono::{DateTime, Days, Local, NaiveDate, TimeZone};
use temps::chrono::{
    ChronoProvider, DayReference, DayTime, Direction, Language, TimeExpression as Expr, TimeParser,
    TimeUnit, parse,
};

pub fn when(input: &str) -> Option<i64> {
    resolve(input, Local::now())
}

fn morning(day: NaiveDate) -> Option<DateTime<Local>> {
    Local
        .from_local_datetime(&day.and_hms_opt(8, 0, 0)?)
        .earliest()
}

fn resolve(input: &str, now: DateTime<Local>) -> Option<i64> {
    if input.len() > 128 || input.trim().is_empty() {
        return None;
    }
    let mut text = input.split_whitespace().collect::<Vec<_>>().join(" ");
    text.make_ascii_lowercase();
    let input = text.strip_prefix("remind me ").unwrap_or(&text);
    let input = input.strip_prefix("on ").unwrap_or(input);
    // Keep the existing presets cheap to draw. Short durations are elapsed time.
    if matches!(input, "tomorrow" | "next week") {
        let days = if input == "tomorrow" { 1 } else { 7 };
        return Some(morning(now.date_naive().checked_add_days(Days::new(days))?)?.timestamp());
    }
    let short = input.strip_prefix("in ").unwrap_or(input);
    if let Some(unit) = short.chars().last()
        && let Some(seconds) = match unit {
            'm' => Some(60),
            'h' => Some(3600),
            'd' => Some(86400),
            _ => None,
        }
        && let Ok(n) = short.strip_suffix(unit)?.trim().parse::<i64>()
    {
        return (1..=3650)
            .contains(&n)
            .then(|| now.timestamp() + n * seconds);
    }
    let expr = english(input)?;
    let mut due = ChronoProvider::at(now).parse_expression(expr).ok()?;
    if matches!(
        expr,
        Expr::Day(_) | Expr::Date(_) | Expr::YearlessDate { time: None, .. }
    ) || matches!(expr, Expr::Absolute(date) if date.hour.is_none())
    {
        due = morning(due.date_naive())?;
    }
    // An unqualified weekday refers to its next occurrence, including today.
    if due <= now
        && let Expr::Day(day) | Expr::DayTime(DayTime { day, .. }) = expr
        && matches!(day, DayReference::Weekday { modifier: None, .. })
    {
        due = due.checked_add_days(Days::new(7))?;
    }
    (due > now && due.signed_duration_since(now).num_seconds() <= 3650 * 86400)
        .then_some(due.timestamp())
}

fn english(input: &str) -> Option<Expr> {
    let parse = |text: &str| parse(text, Language::English).ok();
    if let Some(expr) = parse(input) {
        return Some(expr);
    }
    let duration = |text: &str| {
        let Expr::Relative(rel) = parse(&format!("in {text}"))? else {
            return None;
        };
        (rel.direction == Direction::Future && rel.amount > 0).then_some(rel)
    };
    if !input.starts_with("in ")
        && let Some(rel) = duration(input)
    {
        return Some(Expr::Relative(rel));
    }
    let relative = input.strip_prefix("in ").unwrap_or(input);
    if let Some((a, b)) = relative.split_once(" and ") {
        return Some(Expr::RelativeSum([duration(a)?, duration(b)?]));
    }
    // Day and week offsets with a clock time use the target day's local clock.
    if let Some((offset, clock)) = relative.split_once(" at ") {
        let days = match offset {
            "next week" => 7,
            _ => {
                let rel = duration(offset)?;
                match rel.unit {
                    TimeUnit::Day => rel.amount,
                    TimeUnit::Week => rel.amount.checked_mul(7)?,
                    _ => return None,
                }
            }
        };
        let Expr::Time(time) = parse(clock)? else {
            return None;
        };
        return Some(Expr::DayTime(DayTime {
            day: DayReference::DaysFromToday(days.try_into().ok()?),
            time,
        }));
    }
    // Reorder "3 pm tomorrow" and "at 9am on next Monday" for the same
    // date-first grammar, including month names and weekday modifiers.
    let clock_first = input.strip_prefix("at ").unwrap_or(input);
    if clock_first != input
        && let Some(Expr::Time(time)) = parse(clock_first)
    {
        return Some(Expr::Time(time));
    }
    let (first, rest) = clock_first.split_once(' ')?;
    let (clock, date) = match rest.split_once(' ') {
        Some(("am" | "pm", date)) => (clock_first.strip_suffix(date)?.trim_end(), date),
        _ => (first, rest),
    };
    let date = date.strip_prefix("on ").unwrap_or(date);
    parse(&format!("{date} at {clock}"))
}

#[cfg(test)]
mod tests {
    use super::*;
    #[cfg(target_arch = "wasm32")]
    use wasm_bindgen_test::wasm_bindgen_test as test;

    #[test]
    fn tomorrow_keeps_local_clock_time_across_dst_and_year_boundaries() {
        for (year, month, day) in [(2027, 3, 13), (2027, 11, 6), (2026, 12, 31)] {
            let now = Local.with_ymd_and_hms(year, month, day, 19, 30, 0).unwrap();
            let next = now.date_naive().succ_opt().unwrap();
            for (input, hour) in [("tomorrow", 8), ("tomorrow at 3pm", 15)] {
                let expected = next
                    .and_hms_opt(hour, 0, 0)
                    .unwrap()
                    .and_local_timezone(Local)
                    .unwrap();
                assert_eq!(resolve(input, now), Some(expected.timestamp()));
            }
            assert_eq!(resolve("in 24 hours", now), Some(now.timestamp() + 86400));
        }
    }

    #[test]
    fn phrases_resolve_against_the_same_local_clock() {
        let local = |day, hour, minute| {
            Local
                .with_ymd_and_hms(2026, 12, day, hour, minute, 0)
                .unwrap()
        };
        let now = local(21, 17, 52);
        for (phrase, day, hour, minute) in [
            ("Tomorrow at 3pm", 22, 15, 0),
            ("tomorrow  3:30 PM", 22, 15, 30),
            ("3 pm tomorrow", 22, 15, 0),
            ("remind me tomorrow at 3pm", 22, 15, 0),
            ("9am next Monday", 28, 9, 0),
            ("on Friday at noon", 25, 12, 0),
            ("at 6 pm", 21, 18, 0),
            ("tomorrow", 22, 8, 0),
            ("next week", 28, 8, 0),
            (" NEXT   WEEK ", 28, 8, 0),
            ("next week at noon", 28, 12, 0),
            ("next Monday at 9am", 28, 9, 0),
            ("monday at 3pm", 28, 15, 0),
            ("Friday morning", 25, 8, 0),
            ("at 4pm on friday", 25, 16, 0),
            ("Friday", 25, 8, 0),
            ("Dec 28", 28, 8, 0),
            ("December 28th at 5 pm", 28, 17, 0),
            ("15:00", 22, 15, 0),
            ("in two hours", 21, 19, 52),
            ("in 1 hour and 30 minutes", 21, 19, 22),
            ("30 minutes", 21, 18, 22),
            ("in 30m", 21, 18, 22),
            ("in two days at 4pm", 23, 16, 0),
        ] {
            assert_eq!(
                resolve(phrase, now),
                Some(local(day, hour, minute).timestamp()),
                "{phrase}"
            );
        }
        for phrase in [
            "now",
            "today at 4pm",
            "yesterday",
            "2 hours ago",
            "tomorrow at",
            "tomorrow at 25pm",
            "tomorrow at 3pm foo",
            "December 30, 2020",
            "in 300000 years",
            "3651m",
            "invalid",
            "in 0 minutes",
        ] {
            assert_eq!(resolve(phrase, now), None, "{phrase}");
        }
    }
}
