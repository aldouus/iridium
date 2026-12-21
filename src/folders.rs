use crate::{
    mail::Folder,
    state::{Panel, State},
};

pub enum Target {
    Mail(Folder),
    Search(String),
    Show(Panel),
    Settings,
}

pub struct Entry {
    pub name: String,
    pub target: Target,
    pub depth: usize,
    pub divider: bool,
}

impl Entry {
    fn new(name: &str, target: Target) -> Self {
        Self {
            name: name.into(),
            target,
            depth: 0,
            divider: false,
        }
    }

    pub fn active(&self, s: &State) -> bool {
        match &self.target {
            Target::Mail(Folder::Important) => {
                matches!(s.folder, Folder::Important | Folder::Other)
            }
            Target::Mail(f) => *f == s.folder,
            Target::Search(q) => s.folder == Folder::Search && s.query == *q,
            Target::Show(_) | Target::Settings => false,
        }
    }
}

impl State {
    pub fn folder_entries(&self) -> Vec<Entry> {
        use Folder::*;
        use Target::{Mail, Show};
        let mut rows = vec![
            Entry::new("Inbox", Mail(Important)),
            Entry::new("Starred", Mail(Starred)),
            Entry::new("Drafts", Mail(Drafts)),
            Entry::new("Sent", Mail(Sent)),
            Entry::new("Done", Mail(Done)),
            Entry::new("Auto Archived", Mail(AutoArchived)),
            Entry::new("Scheduled", Mail(Outbox)),
            Entry::new("Reminders", Mail(Reminders)),
            Entry::new("Snippets", Show(Panel::Snippets)),
            Entry::new("Spam", Mail(Spam)),
            Entry::new("Trash", Mail(Trash)),
            Entry::new("Calendar", Mail(Calendar)),
            Entry::new("Commands", Show(Panel::Commands)),
            Entry::new("Settings", Target::Settings),
        ];
        let mut auto = Entry::new("Auto Labels", Show(Panel::Rules));
        auto.divider = true;
        rows.push(auto);
        for (category, title) in [
            ("PROMOTIONS", "Marketing"),
            ("UPDATES", "Updates"),
            ("SOCIAL", "Social"),
            ("FORUMS", "Forums"),
        ] {
            let id = format!("CATEGORY_{category}");
            if self.mail.labels.contains_key(&id) || self.mail.threads.iter().any(|t| t.has(&id)) {
                let mut entry = Entry::new(
                    title,
                    Target::Search(format!("category:{}", category.to_lowercase())),
                );
                entry.depth = 1;
                rows.push(entry);
            }
        }
        let mut labels = self
            .mail
            .labels
            .iter()
            .filter(|(id, name)| id != name)
            .map(|(_, name)| name)
            .chain(self.mail.threads.iter().flat_map(|t| t.custom()))
            .collect::<std::collections::BTreeSet<_>>()
            .into_iter()
            .cloned()
            .chain(self.auto_labels())
            .filter(|name| !name.is_empty() && name != "Iridium/Muted")
            .collect::<Vec<_>>();
        labels.sort_by_cached_key(|name| (!name.starts_with("Iridium/"), name.to_lowercase()));
        labels.dedup();
        for label in labels {
            let mut entry = Entry::new(
                label.rsplit('/').next().unwrap_or(&label),
                Target::Search(format!("label:\"{label}\"")),
            );
            entry.depth = label.matches('/').count();
            rows.push(entry);
        }
        let mut all = Entry::new("All Mail", Mail(All));
        all.divider = true;
        rows.push(all);
        for folder in [Muted, Opens, Chat] {
            rows.push(Entry::new(folder.name(), Mail(folder)));
        }
        for query in &self.mail.splits {
            rows.push(Entry::new(
                self.split_name(query),
                Target::Search(query.clone()),
            ));
        }
        rows.push(Entry::new(
            "Split Inbox Settings",
            Show(Panel::SplitSettings),
        ));
        rows
    }

    pub fn open_folder_entry(&mut self, i: usize) {
        if let Some(entry) = self.folders.get(i) {
            match &entry.target {
                Target::Mail(f) => self.choose(*f),
                Target::Show(panel) => self.show(*panel),
                Target::Search(query) => self.search(query.clone()),
                Target::Settings => {
                    self.panel = Panel::None;
                    self.settings_cursor = Some(0);
                }
            }
        }
    }
}
