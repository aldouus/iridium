use super::*;

impl Api {
    pub(super) async fn calendar_info(&self, path: &str) -> Value {
        request(
            self.client
                .get(format!("{}/{path}", self.calendar_url))
                .bearer_auth(&self.access),
        )
        .await
        .unwrap_or_default()
    }

    pub async fn rsvp(mut self, id: &str, email: &str, status: &str) -> Result<()> {
        self.authorize().await?;
        let mut url =
            url::Url::parse(&format!("{}/calendars/primary/events", self.calendar_url)).unwrap();
        url.path_segments_mut().unwrap().push(id);
        request(
            self.client
                .patch(url)
                .bearer_auth(&self.access)
                .json(&json!({
                    "attendeesOmitted": true,
                    "attendees": [{"email":email,"responseStatus":status}]
                })),
        )
        .await?;
        Ok(())
    }
}

fn meeting(v: &Value, description: &str, links: &[String]) -> String {
    let video = list(&v["conferenceData"]["entryPoints"])
        .iter()
        .filter(|point| point["entryPointType"] == "video")
        .filter_map(|point| point["uri"].as_str())
        .chain(v["hangoutLink"].as_str());
    let fallback = mime::links(v["location"].as_str().unwrap_or_default())
        .chain(mime::links(description))
        .chain(links.iter().map(String::as_str))
        .filter(|link| mime::meeting_url(link));
    video
        .chain(fallback)
        .find(|link| link.starts_with("https://") && mime::web_url(link))
        .unwrap_or_default()
        .into()
}

pub(super) fn decode(v: &Value, palette: &Value, primary: &Value) -> Event {
    let mut guests = list(&v["attendees"])
        .iter()
        .map(|g| Guest {
            name: string(&g["displayName"]),
            email: string(&g["email"]),
            optional: g["optional"] == true,
            organizer: g["organizer"] == true
                || g["email"].is_string() && g["email"] == v["organizer"]["email"],
            me: g["self"] == true,
            response: string(&g["responseStatus"]),
        })
        .collect::<Vec<_>>();
    if !guests.iter().any(|g| g.organizer) && v["organizer"]["email"].is_string() {
        guests.push(Guest {
            name: string(&v["organizer"]["displayName"]),
            email: string(&v["organizer"]["email"]),
            organizer: true,
            ..Guest::default()
        });
    }
    guests.sort_by_key(|g| !g.organizer);
    let raw = string(&v["description"]);
    let mut description = if raw.contains('<') {
        mime::html_to_text(&raw)
    } else {
        raw.clone()
    };
    let links = mime::anchor_urls(&raw, &description);
    let meeting = meeting(v, &description, &links);
    for link in links {
        if link != meeting {
            description.push('\n');
            description.push_str(&link);
        }
    }
    let color = palette["event"][string(&v["colorId"])]["background"]
        .as_str()
        .or_else(|| primary["backgroundColor"].as_str())
        .or_else(|| palette["calendar"][string(&primary["colorId"])]["background"].as_str())
        .unwrap_or("#4285f4")
        .into();
    Event {
        id: string(&v["id"]),
        ical_uid: string(&v["iCalUID"]),
        color,
        guests,
        description,
        meeting,
        title: v["summary"].as_str().unwrap_or("(untitled event)").into(),
        all_day: v["start"]["date"].is_string(),
        start: event_time(&v["start"]),
        end: event_time(&v["end"]),
        place: string(&v["location"]),
        url: string(&v["htmlLink"]),
    }
}
