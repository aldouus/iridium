use crate::state::{Panel, State};
use rune::TextEdit;
use serde::{Deserialize, Serialize};
pub const CALENDAR_QUERY: &str = "filename:ics OR from:calendar-notification@google.com";

#[derive(Default, Clone, Serialize, Deserialize)]
pub struct Options {
    pub name: String,
    pub definition: String,
    pub labels: Vec<String>,
    pub require_all: bool,
    pub also_in_inbox: bool,
    pub hide_empty: bool,
    pub custom: bool,
}
#[derive(Default)]
pub struct Form {
    pub origin: Panel,
    pub original: String,
    pub name: TextEdit,
    pub definition: TextEdit,
    pub options: Options,
    pub picking_labels: bool,
}
impl Form {
    pub fn preset(&self) -> Option<&'static Preset> {
        if self.options.custom {
            return None;
        }
        PRESETS.iter().find(|p| p.query == self.original)
    }
    pub fn query(&self) -> String {
        let base = self.definition.text.trim();
        let labels = self
            .options
            .labels
            .iter()
            .map(|l| format!("label:\"{}\"", l.replace('"', "")))
            .collect::<Vec<_>>();
        if labels.is_empty() {
            return base.into();
        }
        let labels = labels.join(" OR ");
        if base.is_empty() {
            return labels;
        }
        let join = if self.options.require_all {
            " "
        } else {
            " OR "
        };
        format!("({base}){join}({labels})")
    }
    pub fn valid(&self) -> bool {
        !self.name.text.trim().is_empty()
            && (!self.definition.text.trim().is_empty() || !self.options.labels.is_empty())
    }
}

pub struct Preset {
    pub category: &'static str,
    pub name: &'static str,
    pub query: &'static str,
    pub description: &'static str,
}
pub const CATEGORIES: &[&str] = &[
    "General",
    "Collaboration",
    "Product Development",
    "Project Management",
    "Document Signing",
    "Sales",
    "Hiring",
    "Meetings & Recordings",
    "Finance",
    "Travel",
];
macro_rules! presets {
    ($( $group:literal => [$(($name:literal,$query:literal,$description:literal)),+ $(,)?]),+ $(,)?) => {
        pub const PRESETS:&[Preset]=&[$($(Preset{category:$group,name:$name,query:$query,description:$description},)+)+];
    };
}
presets! {
"General"=>[
    ("Unread","is:unread","Conversations you have not read yet."),
    ("Calendar","filename:ics OR from:calendar-notification@google.com","Calendar invitations and meeting updates."),
    ("Starred","is:starred","Messages you marked with a star."),
    ("Attachments","has:attachment","Files and documents sent by email."),
    ("Important","is:important","Mail marked as important by Gmail."),
    ("Receipts","subject:receipt","Receipts for your purchases."),
    ("Travel","subject:flight","Flight notices and confirmations."),
    ("Finance","subject:payment","Payment confirmations and requests."),
    ("Notifications","from:noreply","Updates from automated senders."),
    ("PDFs","filename:pdf","Messages with PDF documents."),
    ("Shipping","subject:shipping","Shipping updates and delivery notices."),
    ("Newsletters","subject:newsletter","Newsletters and recurring editions.")
],
"Collaboration"=>[
    ("Slack","from:slack.com","Mentions and workspace notifications."),
    ("Notion","from:notion.so","Shared pages and comments."),
    ("Google Docs","from:docs.google.com","Document edits and sharing invitations."),
    ("Figma","from:figma.com","Design reviews and file invitations.")
],
"Product Development"=>[
    ("GitHub","from:github.com","Repository activity and review requests."),
    ("GitLab","from:gitlab.com","Merge requests and pipeline alerts."),
    ("Vercel","from:vercel.com","Build status and deployment reports."),
    ("Sentry","from:sentry.io","Application errors and incident updates.")
],
"Project Management"=>[
    ("Linear","from:linear.app","Issues, projects and mentions."),
    ("Asana","from:asana.com","Assignments and project updates."),
    ("Jira","from:atlassian.net","Updates from your Atlassian workspace.")
],
"Document Signing"=>[
    ("DocuSign","from:docusign.net","Signature requests and completed forms."),
    ("Dropbox Sign","from:hellosign.com","Agreements and signature reminders.")
],
"Sales"=>[
    ("HubSpot","from:hubspot.com","Contact and pipeline updates."),
    ("Salesforce","from:salesforce.com","Sales reports and activity alerts."),
    ("Proposals","subject:proposal","New proposals and follow-ups.")
],
"Hiring"=>[
    ("Interviews","subject:interview","Interviews and candidate schedules."),
    ("Greenhouse","from:greenhouse.io","Recruiting and candidate updates."),
    ("Lever","from:lever.co","Messages about applicants.")
],
"Meetings & Recordings"=>[
    ("Zoom","from:zoom.us","Meeting notices and recordings."),
    ("Calendly","from:calendly.com","Bookings and schedule changes."),
    ("Recordings","subject:recording","Recorded calls and presentations.")
],
"Finance"=>[
    ("Invoices","subject:invoice","Invoices and payment requests."),
    ("Stripe","from:stripe.com","Payments and payout reports."),
    ("Statements","subject:statement","Monthly account statements.")
],
"Travel"=>[
    ("Reservations","subject:reservation","Hotel and restaurant reservations."),
    ("Itineraries","subject:itinerary","Trip details and travel plans."),
    ("Boarding passes","subject:boarding","Check-in details and boarding passes.")
]
}

pub fn name(query: &str) -> &str {
    PRESETS
        .iter()
        .find(|p| p.query == query)
        .map_or(query, |p| p.name)
}
impl State {
    pub fn split_name<'a>(&'a self, query: &'a str) -> &'a str {
        self.mail
            .split_options
            .get(query)
            .map_or_else(|| name(query), |o| o.name.as_str())
    }
    pub fn split_active(&self, q: &str) -> bool {
        if q == CALENDAR_QUERY {
            !self.mail.hide_calendar_split
        } else {
            self.mail.splits.iter().any(|s| s == q)
        }
    }
    pub fn edit_split(&mut self, q: &str) {
        let options = self
            .mail
            .split_options
            .get(q)
            .cloned()
            .unwrap_or_else(|| Options {
                name: name(q).into(),
                definition: q.into(),
                custom: !PRESETS.iter().any(|p| p.query == q),
                hide_empty: q == "is:starred",
                ..Default::default()
            });
        self.split_form = Form {
            origin: self.panel,
            original: q.into(),
            name: TextEdit::new(&options.name),
            definition: TextEdit::new(&options.definition),
            options,
            picking_labels: false,
        };
        self.panel = Panel::Split;
    }
    pub fn auto_labels(&self) -> Vec<String> {
        let mut labels = self
            .mail
            .rules
            .iter()
            .filter(|r| !r.label.is_empty())
            .map(|r| format!("Iridium/{}", r.label))
            .chain(
                self.mail
                    .labels
                    .values()
                    .filter(|l| l.starts_with("Iridium/") && *l != "Iridium/Muted")
                    .cloned(),
            )
            .chain(self.split_form.options.labels.iter().cloned())
            .collect::<Vec<_>>();
        labels.sort();
        labels.dedup();
        labels
    }
    pub fn save_split(&mut self) {
        if self.split_form.picking_labels {
            self.split_form.picking_labels = false;
            return;
        }
        if !self.split_form.valid() {
            return;
        }
        let q = self.split_form.query();
        let old = &self.split_form.original;
        if q != *old
            && (self.split_active(&q)
                || self.mail.inactive_splits.contains(&q)
                || q == CALENDAR_QUERY)
        {
            self.toast("A split already uses this definition.");
            return;
        }
        if q != *old && !old.is_empty() {
            self.mail.split_options.remove(old);
            self.mail.splits.retain(|v| v != old);
            self.mail.inactive_splits.retain(|v| v != old);
        }
        let mut options = self.split_form.options.clone();
        options.name = self.split_form.name.text.trim().into();
        options.definition = self.split_form.definition.text.trim().into();
        self.mail.split_options.insert(q.clone(), options);
        self.set_split(&q, true);
        self.dirty();
        self.show(Panel::SplitSettings);
    }
    pub fn presets(&self) -> impl Iterator<Item = &'static Preset> + '_ {
        let term = self.input.text.trim().to_lowercase();
        PRESETS.iter().filter(move |p| {
            if term.is_empty() {
                p.category == CATEGORIES[self.split_category]
            } else {
                [p.name, p.category, p.description, p.query]
                    .iter()
                    .any(|t| t.to_lowercase().contains(&term))
            }
        })
    }
    pub fn set_split(&mut self, query: &str, enabled: bool) {
        if query == CALENDAR_QUERY {
            self.mail.hide_calendar_split = !enabled;
            self.dirty();
            return;
        }
        if self.mail.splits.iter().any(|q| q == query) == enabled {
            return;
        }
        self.mail.splits.retain(|q| q != query);
        self.mail.inactive_splits.retain(|q| q != query);
        if enabled {
            self.mail.splits.push(query.into());
        } else {
            self.mail.inactive_splits.push(query.into());
        }
        self.dirty();
    }
    pub fn split_visible(&self, query: &str) -> bool {
        if !self.mail.hide_empty
            && !self
                .mail
                .split_options
                .get(query)
                .is_some_and(|o| o.hide_empty)
        {
            return true;
        }
        let query = query.to_lowercase();
        self.mail.threads.iter().any(|t| t.matches_search(&query))
    }
}
