//! Offline sample data. Demo actions never enter the network queue.
use crate::mail::*;
use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD as B64};
use chrono::{Duration, Local, TimeZone};
use iridium_types::{Hit, Snippet};

pub const ME: &str = "sam@studio.example";

// A snapshot of the same favicon responses keeps the demo and headless runs offline.
const SERVICES: &[(&str, &str, &[u8])] = &[
    ("Linear", "linear.app", include_bytes!("demo/linear.jpg")),
    ("Notion", "notion.so", include_bytes!("demo/notion.png")),
    ("GitHub", "github.com", include_bytes!("demo/github.png")),
    ("Figma", "figma.com", include_bytes!("demo/figma.png")),
    ("Airbnb", "airbnb.com", include_bytes!("demo/airbnb.png")),
    ("Stripe", "stripe.com", include_bytes!("demo/stripe.png")),
    ("Zoom", "zoom.us", include_bytes!("demo/zoom.png")),
    ("Vercel", "vercel.com", include_bytes!("demo/vercel.png")),
];

pub fn load_favicons(state: &mut crate::State) {
    for &(.., domain, bytes) in SERVICES {
        state.cache_favicon(domain.into(), i64::MAX, bytes.to_vec());
    }
}

fn file(name: &str, mime: &str, contents: &[u8]) -> File {
    File {
        name: name.into(),
        mime: mime.into(),
        size: contents.len() as u64,
        data: B64.encode(contents).into(),
        ..File::default()
    }
}

pub fn guest_list() -> File {
    file(
        "attendee_88149154570_2026_08_20.csv",
        "text/csv",
        b"Name,RSVP\r\nSam,Yes\r\nJane,Yes\r\n",
    )
}

pub fn guide() -> File {
    file(
        "Visitor guide.pdf",
        "application/pdf",
        include_bytes!("demo/open-house.pdf"),
    )
}

pub fn logo() -> File {
    file(
        "Iridium.svg",
        "image/svg+xml",
        include_bytes!("../web/mark.svg"),
    )
}

pub fn meeting(s: &mut crate::State) {
    let m = &mut s.mail.threads[0].messages[0];
    m.subject = "Studio meeting".into();
    let id = "abc123XYZ".repeat(16);
    m.body = format!(
        "Join: https://meet.example.org/join/{id}\n\nSystem reference<https://meet.example.org/session?context={id}%40thread.v2>\n\n>> {id}"
    );
    m.links = vec![format!("https://meet.example.org/options/{id}")];
    s.open(0);
}

pub fn inline(s: &mut crate::State) {
    let m = &mut s.mail.threads[0].messages[0];
    m.files = vec![logo()];
    m.body = "Here is the updated mark.\nIridium\nWhat do you think?\n\nOn Wednesday, Alex wrote:\n>\n> Thanks for sharing the design.\n>\n> On Tuesday, Sam wrote:\n>>\n>> Can you send the latest version?\n>> We need it for the website.\n>\n> Thanks! Application team".into();
    m.inline = Some(vec![InlineImage {
        line: 1,
        alt: "Iridium".into(),
        source: ImageSource::Part(0),
        width: Some(96),
    }]);
    s.open(0);
}

pub fn invitation(s: &mut crate::State, cancelled: bool) {
    let m = &mut s.mail.threads[0].messages[0];
    let (method, title, subject, place, about) = if cancelled {
        (
            "CANCEL",
            "Winter Party: A Night at the Cinema",
            "Registration not accepted for Winter Party: A Night at the Cinema",
            "https://example.org/events/winter-party",
            r"Get up-to-date information at: https://example.org/winter-party\n\nAddress:\nCheck the event page for details.\n\nJoin the studio for a private screening at our neighborhood cinema. The evening starts with a reception in the lobby.\n\nThe doors open at 6:30 PM. Please arrive before the film begins.\nImportant notes:\nBring your ticket and a photo ID. The theater has step-free access and reserved seating.\n\nThe last train departs at 11:15 PM.",
        )
    } else {
        (
            "REQUEST",
            "Design review",
            "Invitation: Design review",
            "https://meet.google.com/abc-defg-hij",
            "Review the latest designs and decide which changes to include in the next release.",
        )
    };
    let ics = format!(
        "BEGIN:VCALENDAR\nVERSION:2.0\nMETHOD:{method}\nBEGIN:VEVENT\nUID:demo-party@example.org\nSUMMARY:{title}\nDTSTART:20261216T183000\nDTEND:20261216T220000\nLOCATION:{place}\nATTENDEE;CN=Sam:mailto:{ME}\nORGANIZER;CN=Studio:mailto:events@example.org\nDESCRIPTION:{about}\nEND:VEVENT\nEND:VCALENDAR"
    );
    m.subject = subject.into();
    m.from = "North Street Studio <events@example.org>".into();
    m.to = ME.into();
    m.unsubscribe = "<https://example.org/unsubscribe>".into();
    m.body.clear();
    m.files = vec![file("invite.ics", "text/calendar", ics.as_bytes())];
    let ids = std::collections::HashMap::new();
    m.invitations = crate::mime::invitations(m, &ids);
    let mut event = m.invitations[0].event.clone();
    let start =
        crate::agenda::midnight(chrono::NaiveDate::from_ymd_opt(2026, 12, 16).unwrap()).unwrap();
    s.mail.events = vec![Event {
        id: "stay".into(),
        title: "Stay at the West End Hotel".into(),
        start,
        end: start + 86400,
        all_day: true,
        color: "#115682".into(),
        ..Event::default()
    }];
    if cancelled {
        newsletter(m);
        s.device.theme = rune::ColorScheme::Dark;
    } else {
        event.id = "design-review".into();
        event.color = "#126694".into();
        event.guests[0].me = true;
        s.mail.events.push(event);
        m.body = "Hello Sam,\n\nI look forward to seeing you at the review.".into();
    }
    s.open_id(s.mail.threads[0].id.clone());
}

fn newsletter(m: &mut Letter) {
    let mut ids = std::collections::HashMap::new();
    for n in 0..4 {
        ids.insert(format!("icon{n}"), m.files.len());
        m.files
            .push(file("symbol.png", "image/png", SERVICES[[1, 2, 3, 5][n]].2));
    }
    let html = r##"<style>.secondary {color:#737373;font-size:14px;line-height:24px}
        .title {font-weight:600;margin-bottom:6px}.hidden {display:none}</style>
        <div class="hidden">This preview should be hidden</div>
        <table role="presentation" width="100%"><tr><td style="padding:16px 36px;text-align:left">
        <img src="cid:icon0" width="22" alt="Studio">
        <div style="height:32px"></div>
        <p class="title">Winter Party: A Night at the Cinema</p>
        <p class="secondary">Registration not accepted</p><hr>
        <p class="secondary">This email includes an attachment that removes the event from your calendar.</p>
        <p class="secondary">Have questions? You can contact the host directly by replying to this email.</p>
        <hr><table width="100%"><tr><td align="left"><b>North Street</b></td>
        <td align="right"><a href="https://example.org/news"><img src="cid:icon1" width="18" alt="News"></a>
        <a href="https://example.org/design"><img src="cid:icon2" width="18" alt="Design"></a>
        <a href="https://example.org/info"><img src="cid:icon3" width="18" alt="Info"></a></td></tr></table>
        <p style="margin-top:18px"><a href="https://example.org/unsubscribe">Unsubscribe or manage notification preferences</a></p>
        </td></tr></table>"##;
    crate::mime::layout::decode(html, &ids, m);
    m.links = crate::mime::anchor_urls(html, &m.body);
}

pub fn html(s: &mut crate::State) {
    let m = &mut s.mail.threads[0].messages[0];
    m.subject = "Winter screening".into();
    m.files.clear();
    m.body.clear();
    newsletter(m);
    s.open_id(s.mail.threads[0].id.clone());
}

pub fn shipping(s: &mut crate::State) {
    s.device.theme = rune::ColorScheme::Dark;
    let m = &mut s.mail.threads[0].messages[0];
    m.subject = "Your order has shipped".into();
    m.from = "North Street Store <orders@example.org>".into();
    m.body =
        "Your Orders\nhttps://example.org/orders\nTrack package\nhttps://example.org/track".into();
    m.files = vec![
        logo(),
        file(
            "parcel.svg",
            "image/svg+xml",
            include_bytes!("demo/parcel.svg"),
        ),
    ];
    let ids = [("mark".into(), 0), ("parcel".into(), 1)].into();
    let html = include_str!("demo/shipping.html");
    crate::mime::layout::decode(html, &ids, m);
    m.links = crate::mime::anchor_urls(html, &m.body);
    s.open(0);
}

pub fn mailbox() -> Mailbox {
    let mut mail = Mailbox {
        aliases: vec![ME.into(), "hello@studio.example".into()],
        ..Mailbox::default()
    };
    let data = [
        (
            "Alex Morgan",
            "Partnership opportunity",
            "Hi Sam, I’d love to discuss a collaboration between our studios. Would you have time this week?",
            0,
        ),
        (
            "Ksenia Park",
            "Feedback on the new inbox",
            "Thanks for taking the time to walk through the latest build. I left a few notes in the file.",
            0,
        ),
        (
            "Linear",
            "You’ve been assigned to Design review",
            "Maya assigned you to the design review for the mobile navigation.",
            0,
        ),
        (
            "Jane Williams",
            "October campaign · final assets",
            "I’ve attached the logo, the final copy and the guest list. Let me know if anything else needs a pass.",
            0,
        ),
        (
            "Notion",
            "Sam, here’s what you missed",
            "Three new comments in Product strategy and two mentions in Design.",
            0,
        ),
        (
            "Eli Brooks",
            "Dinner on Thursday?",
            "That place on Grand has a table at seven. Should I grab it?",
            0,
        ),
        (
            "Alex Morgan",
            "Re: Studio visit",
            "The front desk has your name. Take the elevator to the fourth floor.",
            1,
        ),
        (
            "GitHub",
            "[studio/web] Simplify the navigation",
            "Mina requested your review on pull request #184.",
            1,
        ),
        (
            "Nora Chen",
            "Revised project timeline",
            "We can deliver the first cut next Friday. Does that still work for your team?",
            2,
        ),
        (
            "Figma",
            "Maya mentioned you in Mobile",
            "Can you double check the spacing here before we share?",
            2,
        ),
        (
            "Jon Bell",
            "Brand guidelines",
            "These look great. Can we use the smaller lockup for the newsletter?",
            3,
        ),
        (
            "Airbnb",
            "Your reservation is confirmed",
            "You’re all set for your trip to Copenhagen. View your itinerary and check-in details.",
            3,
        ),
        (
            "Jane Williams",
            "A few notes from today",
            "I put everything in one place so the team can add their thoughts.",
            4,
        ),
        (
            "Stripe",
            "Your monthly report is ready",
            "Your activity summary is now available in your dashboard.",
            5,
        ),
        (
            "Maya Patel",
            "Research interviews",
            "We have six confirmed sessions next week. I sent invites for the first two.",
            6,
        ),
        (
            "Studio North",
            "Studio open house",
            "Join us for a day of print and conversation. I’ve attached the visitor guide and program.",
            8,
        ),
        (
            "Parker Jones",
            "Website handoff",
            "The staging site is ready for your review. We’re still waiting for the portraits.",
            9,
        ),
        (
            "Zoom",
            "Meeting recording is available",
            "Your recording of the weekly design critique is ready.",
            10,
        ),
        (
            "Olivia Reed",
            "New proposal",
            "Good to see you last week. Here is the revised scope we discussed.",
            11,
        ),
        (
            "Vercel",
            "Production deployment succeeded",
            "Your latest changes are now live on the production domain.",
            12,
        ),
        (
            "Eli Brooks",
            "Re: Shortlist",
            "I’d pick the second option. The type feels much easier to read.",
            13,
        ),
        (
            "The Browser",
            "Five good reads",
            "A field guide to better questions and four other stories.",
            14,
        ),
        (
            "Avery Kim",
            "Re: Portfolio review",
            "Friday morning works. See you at the studio.",
            15,
        ),
        (
            "Alex Morgan",
            "Workshop schedule",
            "Is there room to add another session after lunch?",
            16,
        ),
        (
            "The Daily",
            "Your morning digest",
            "A collection of today’s stories, selected by the editors.",
            1,
        ),
        (
            "Readwise",
            "Your highlights",
            "Here are five highlights from your reading this week.",
            2,
        ),
        (
            "Are.na",
            "Connections this week",
            "New blocks in your Typography channel.",
            3,
        ),
        (
            "Dwell",
            "A home in the woods",
            "A cabin designed for the seasons.",
            5,
        ),
        (
            "Sam Lee",
            "Rescheduling our project meeting",
            "Would Tuesday at ten work instead?",
            1,
        ),
        (
            "Sam Lee",
            "Notes for the next critique",
            "I’d like to focus on the first five minutes of the experience.",
            2,
        ),
        (
            "Taylor King",
            "Travel confirmation",
            "Your flight leaves on Sunday morning.",
            3,
        ),
    ];
    for (i, (sender, subject, preview, days)) in data.iter().enumerate() {
        let date = now() - days * 86400 - (i as i64 + 1) * 1080;
        let domain = SERVICES
            .iter()
            .find(|service| service.0 == *sender)
            .map_or("example.org", |service| service.1);
        let from = format!(
            "{sender} <{}@{domain}>",
            sender.to_lowercase().replace(' ', ".")
        );
        let first = sender.split_whitespace().next().unwrap();
        let mut m = Letter {
            id: format!("m{i}"),
            from,
            to: ME.into(),
            subject: subject.to_string(),
            date,
            reference: format!("<{i}@example.org>"),
            body: format!("Hi Sam,\n\n{preview}\n\nBest,\n{first}"),
            ..Letter::default()
        };
        let mut labels = vec!["INBOX"];
        if i < 24 {
            labels.push("IMPORTANT")
        } else {
            labels.push("CATEGORY_UPDATES");
            m.unsubscribe = "<mailto:leave@example.org>".into()
        }
        if !matches!(i, 1 | 4 | 6 | 10 | 14 | 19 | 28..) {
            labels.push("UNREAD")
        }
        if matches!(i, 2 | 9 | 15) {
            labels.push("STARRED")
        }
        if i == 3 {
            labels.push("Studio");
            m.files = vec![
                logo(),
                guest_list(),
                file("campaign.txt", "text/plain", b"Studio North"),
            ];
        }
        if i == 15 {
            m.files.push(guide());
        }
        if i == 0 {
            m.body="Hi Sam,\n\nI’d love to discuss a collaboration between our studios. We’re organizing a small exhibition about the changing shape of independent publishing.\n\nYour work on the Field Notes series came up in our last planning session. I think it would be a perfect fit for the opening room.\n\nWould you have time for a call on Thursday or Friday? I can send a few images and the floor plan in advance.\n\nBest,\nAlex Morgan\nStudio North".into();
        }
        if i == 28 || i == 29 {
            labels = vec![if i == 28 { "SENT" } else { "DRAFT" }];
            m.from = ME.into();
            m.to = "alex.morgan@example.org".into();
            m.sent = i == 28;
            m.draft = i == 29;
        }
        if i == 30 {
            labels.clear()
        }
        let mut messages = vec![];
        if i == 6 || i == 8 {
            messages.push(Letter {
                id: format!("prior-{i}"),
                from: ME.into(),
                to: m.from.clone(),
                sent: true,
                body: "Could you send the details when you have a moment?\n\nThanks,\nSam".into(),
                date: date - 7200,
                subject: m.subject.clone(),
                ..Letter::default()
            });
        }
        messages.push(m);
        mail.threads.push(Thread {
            reminded_at: 0,
            id: i.to_string(),
            labels: labels.into_iter().map(String::from).collect(),
            messages,
            snippet: preview.to_string(),
        });
    }
    for (i, name) in [(28, "Alex Morgan"), (3, "Jane Williams"), (8, "Nora Chen")] {
        mail.features.opens.push(Hit {
            thread: i.to_string(),
            message: mail.threads[i].last().subject.clone(),
            recipient: name.into(),
            at: now() - [120, 2760, 86400][mail.features.opens.len()],
            ..Hit::default()
        });
    }
    mail.features.snippets.push(Snippet {
        id: "hello".into(),
        name: "Quick thanks".into(),
        html: "Thanks for sending this over. I’ll take a look and get back to you today.".into(),
        ..Snippet::default()
    });
    mail.chats = vec![
        (
            "Design".into(),
            "Maya · The latest screens are ready.".into(),
        ),
        ("Studio".into(), "Jon · Lunch at noon?".into()),
    ];
    mail.events = events(0);
    mail
}
pub fn events(offset: i64) -> Vec<Event> {
    use chrono::Datelike;
    let today = Local::now().date_naive();
    let start = today - Duration::days(today.weekday().num_days_from_sunday() as i64)
        + Duration::weeks(offset);
    [
        (0, 13, "Design review"),
        (1, 15, "Onboarding"),
        (2, 9, "Weekly sync"),
        (3, 10, "Usability check"),
        (3, 16, "Legal review"),
        (4, 12, "Demo dry run"),
        (5, 12, "Project kickoff"),
    ]
    .into_iter()
    .map(|(day, hour, name)| {
        let start = Local
            .from_local_datetime(
                &(start + Duration::days(day))
                    .and_hms_opt(hour, 0, 0)
                    .unwrap(),
            )
            .earliest()
            .unwrap()
            .timestamp();
        Event {
            id: format!("demo-{day}-{hour}"),
            ical_uid: format!("demo-{day}-{hour}@example.org"),
            color: [
                "#039be5", "#7986cb", "#0b8043", "#d50000", "#8e24aa", "#f4511e",
            ][day as usize]
                .into(),
            guests: vec![
                Guest {
                    name: "Alex Morgan".into(),
                    organizer: true,
                    response: "accepted".into(),
                    ..Guest::default()
                },
                Guest {
                    email: ME.into(),
                    me: true,
                    ..Guest::default()
                },
            ],
            description: "Review the latest changes and agree on next steps.".into(),
            meeting: "https://meet.google.com/".into(),
            all_day: false,
            title: name.into(),
            start,
            end: start + 3600,
            place: "Studio".into(),
            url: String::new(),
        }
    })
    .collect()
}
