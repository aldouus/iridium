use super::*;
use axum::{
    Json, Router,
    extract::Query,
    http::{HeaderMap, StatusCode},
    routing::{get, post},
};

#[test]
fn multipart_shipping_email_keeps_the_layout_and_hides_tracking_urls() {
    let plain = "Your Orders\nhttps://example.org/orders\nTrack package\nhttps://example.org/track";
    let html = format!(
        r##"<body bgcolor="#ffffff"><table role="presentation"><tr><td>
        <a href="https://example.org/r?target=orders">Your Orders</a>
        {}<img src="https://example.org/box.png" width="96">
        <a href="https://example.org/r?target=track" style="background-color:#ffd814">Track package</a>{}
        </td></tr></table></body>"##,
        "<table role='presentation'><tr><td>".repeat(9),
        "</td></tr></table>".repeat(9)
    );
    let payload = json!({"mimeType":"multipart/alternative","parts":[
        {"mimeType":"text/plain","body":{"data":B64.encode(plain)}},
        {"mimeType":"text/html","body":{"data":B64.encode(html)}}
    ]});
    let data = json!({"id":"order","messages":[{"id":"shipping","payload":payload}]});
    let t = decode_thread(&data, &HashMap::new()).unwrap();
    assert_eq!(t.last().body, plain);
    assert_eq!(t.last().links.len(), 2);
    let t: Thread = serde_json::from_str(&serde_json::to_string(&t).unwrap()).unwrap();
    assert_eq!(t.last().inline.as_ref().unwrap().len(), 1);
    let mut rt = crate::tests::runtime((1440., 1000.));
    rt.state.mail.threads = vec![t];
    rt.state.open_id("order".into());
    rt.invalidate();
    rt.frame(0.);
    let elements = rt.elements();
    let visible = elements
        .iter()
        .filter(|e| e.path.contains("/letter-0/"))
        .filter_map(|e| e.text.as_deref())
        .collect::<Vec<_>>()
        .join("\n");
    assert!(
        !visible.contains("https://"),
        "Displayed raw URLs instead of the order layout:\n{visible}"
    );
    assert!(rt.find("html-0").is_some());
    assert!(visible.contains("Track package"));
    assert!(rt.find("message-links-0").is_none());
}

#[test]
fn returned_reminder_bumps_thread_without_becoming_reply_target() {
    let data = json!({"id":"t","messages":[
        {"id":"real","internalDate":"100000","snippet":"Real body","payload":{"headers":[
            {"name":"From","value":"person@example.org"},{"name":"Subject","value":"Meeting"}]}},
        {"id":"notification","internalDate":"900000","labelIds":["INBOX"],"payload":{"headers":[
            {"name":"From","value":"Iridium Reminder <reminder@iridium.invalid>"},
            {"name":"X-Iridium-Reminder","value":"key"}]}}
    ]});
    let t = decode_thread(&data, &HashMap::new()).unwrap();
    assert_eq!(t.activity(), 900);
    assert_eq!(t.last().date, 100);
    assert_eq!(t.snippet, "Real body");
    assert!(t.has("INBOX"));
    assert!(!t.replied_since(200));
    assert_eq!(
        mime::reply(&t.id, t.last(), &[], false, false).to,
        "person@example.org"
    );
}

async fn fixture() -> Api {
    let router = Router::new()
        .route("/colors",get(||async{Json(json!({"event":{"7":{"background":"#112233"}}}))}))
        .route("/users/me/calendarList/primary",get(||async{Json(json!({"backgroundColor":"#eecc00"}))}))
        .route("/calendars/primary/events/review",axum::routing::patch(|headers:HeaderMap,Json(data):Json<Value>|async move {
            assert_eq!(headers["authorization"],"Bearer google");
            assert_eq!(data,json!({"attendeesOmitted":true,"attendees":[{"email":"guest@example.com","responseStatus":"accepted"}]}));
            Json(json!({"id":"review"}))
        }))
        .route(
            "/accounts/a/access",
            post(|headers: HeaderMap| async move {
                assert_eq!(headers["authorization"], "Bearer session");
                Json(json!({"token":"google","expires":123}))
            }),
        )
        .route(
            "/profile",
            get(|| async { Json(json!({"historyId":"50"})) }),
        )
        .route(
            "/settings/sendAs",
            get(|| async {
                Json(json!({"sendAs":[
            {"sendAsEmail":"me@example.org","isPrimary":true},
            {"sendAsEmail":"work@example.org","verificationStatus":"accepted"},
            {"sendAsEmail":"unknown@example.org","verificationStatus":"pending"}]}))
            }),
        )
        .route(
            "/labels",
            get(|| async {
                Json(json!({"labels":[
                    {"id":"Label_1","name":"Work", "type":"user"},
                    {"id":"INBOX","name":"Inbox","type":"system"}
                ]}))
            }),
        );
    let router=router
        .route("/threads/partial", get(|| async { Json(json!({"id":"partial", "messages":[{
            "id":"partial-msg", "payload":{"parts":[
                {"mimeType":"text/html","body":{"data":B64.encode("<b>Invitation</b>")}},
                {"mimeType":"text/calendar","body":{"attachmentId":"unavailable","size":250}}
            ]}
        }]})) }))
        .route("/threads/invite", get(|| async { Json(json!({"id":"invite", "messages":[{
            "id":"invite-msg", "payload":{"mimeType":"multipart/alternative", "parts":[
                {"mimeType":"text/html", "body":{"attachmentId":"body","size":40}},
                {"mimeType":"text/calendar; method=CANCEL", "body":{"attachmentId":"invite","size":512}},
                {"mimeType":"application/octet-stream","filename":"ATT0001.ICS","body":{"data":B64.encode(INVITE)}}
            ]}
        }]})) }))
        .route("/messages/invite-msg/attachments/body", get(|| async {
            Json(json!({"data": B64.encode("<p>Updated <b>registration</b></p>")}))
        }))
        .route("/messages/invite-msg/attachments/invite", get(|| async {
            Json(json!({"data": B64.encode(INVITE)}))
        }))
        .route("/threads",get(|Query(q):Query<HashMap<String,String>>|async move{
            if q.contains_key("pageToken"){
                Json(json!({"threads":[{"id":"two"}]}))
            }else{
                Json(json!({"threads":[{"id":"one"}],"nextPageToken":"next"}))
            }
        }))
        .route("/threads/one",get(|headers:HeaderMap|async move{
            assert_eq!(headers["authorization"],"Bearer google");
            Json(json!({"id":"one","messages":[{"id":"message","internalDate":"123000","labelIds":["INBOX","UNREAD","Label_1"],
                "snippet":"A &amp; B","payload":{"headers":[{"name":"subject","value":"Hello"},{"name":"Message-ID","value":"<a@test.org>"}],
                "mimeType":"multipart/mixed","parts":[{"mimeType":"text/html","body":{"data":B64.encode("<p>From Gmail</p>")}},
                {"mimeType":"image/png","filename":"photo.png","body":{"size":3,"attachmentId":"file"}},
                {"mimeType":"image/svg+xml","filename":"art.svg","body":{"size":6000000,"attachmentId":"large"}},
                {"mimeType":"Application/PDF; name=guide","body":{"size":2962,"attachmentId":"guide"}}]}}]}))
        }))
        .route("/messages/message/attachments/file",get(||async{Json(json!({"data":"YWJj"}))}))
        .route("/messages/message/attachments/guide",get(||async{Json(json!({"data":crate::demo::guide().data}))}))
        .route("/messages/message/attachments/large",get(||async{Json(json!({"data":B64.encode(include_bytes!("../../web/mark.svg"))}))}))
        .route("/threads/two",get(||async{
            Json(json!({"id":"two","messages":[{
                "id":"new","labelIds":["INBOX","CATEGORY_SOCIAL"],
                "payload":{"mimeType":"text/plain","body":{"data":"dHdv"}}
            }]}))
        }));
    let router = router
        .route(
            "/history",
            get(|Query(q): Query<HashMap<String, String>>| async move {
                if q["startHistoryId"] == "expired" {
                    return Err(StatusCode::NOT_FOUND);
                }
                if q.contains_key("pageToken") {
                    Ok(Json(json!({"historyId":"60","history":[
                        {"messagesDeleted":[{"message":{"threadId":"missing"}}]}
                    ]})))
                } else {
                    Ok(Json(
                        json!({"historyId":"55","nextPageToken":"p","history":[
                            {"labelsAdded":[{"message":{"threadId":"two"}}]}
                        ]}),
                    ))
                }
            }),
        )
        .route(
            "/threads/two/modify",
            post(|Json(data): Json<Value>| async move {
                assert_eq!(data["addLabelIds"], json!([]));
                assert_eq!(data["removeLabelIds"], json!(["Label_1"]));
                Json(json!({}))
            }),
        )
        .route(
            "/threads/one/modify",
            post(|Json(data): Json<Value>| async move {
                assert_eq!(data["addLabelIds"], json!(["Label_1"]));
                assert_eq!(data["removeLabelIds"], json!(["UNREAD"]));
                Json(json!({}))
            }),
        )
        .route(
            "/messages/send",
            post(|Json(data): Json<Value>| async move {
                assert!(
                    B64.decode(data["raw"].as_str().unwrap())
                        .unwrap()
                        .starts_with(b"Date:")
                );
                Json(json!({"threadId":"one"}))
            }),
        );
    let router=router.route("/calendars/primary/events",get(|headers:HeaderMap,Query(query):Query<HashMap<String,String>>|async move{
        assert_eq!(headers["authorization"],"Bearer google");
        assert_eq!(query["singleEvents"],"true");
        assert!(query.contains_key("timeMin") && query.contains_key("timeMax"));
        if query.contains_key("pageToken") {
            Json(json!({"items":[{"summary":"Review","id":"review","colorId":"7",
                "description":"<a href=\"https://teams.microsoft.com/meet/123\">Join</a>",
                "attendees":[{"email":"guest@example.com","self":true,"responseStatus":"needsAction"}],
                "start":{"dateTime":"2026-12-20T10:00:00-05:00"},
                "end":{"dateTime":"2026-12-20T10:30:00-05:00"}}]}))
        } else {
            Json(json!({"items":[{"summary":"Holiday","start":{"date":"2026-12-20"},
                "end":{"date":"2026-12-21"}},{"status":"cancelled"}],"nextPageToken":"next"}))
        }
    })).route("/spaces",get(|Query(query):Query<HashMap<String,String>>|async move {
        if query.contains_key("pageToken") {
            Json(json!({"spaces":[{"name":"spaces/second"}]}))
        }else{
            Json(json!({"spaces":[{"displayName":"Studio","name":"spaces/first"}],"nextPageToken":"more"}))
        }
    })).route("/spaces/first/messages",get(|Query(query):Query<HashMap<String,String>>|async move{
        assert_eq!(query["orderBy"],"createTime desc");
        assert_eq!(query["pageSize"],"1");
        Json(json!({"messages":[{"text":"The prints arrived."}]}))
    }));
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let url = format!("http://{}", listener.local_addr().unwrap());
    tokio::spawn(async move { axum::serve(listener, router).await.unwrap() });
    let mut api = Api::new(url.clone(), "session".into(), "a".into());
    api.calendar_url = url.clone();
    api.chat_url = url.clone();
    api.gmail = url;
    api
}

#[tokio::test]
async fn linked_thread_can_load_outside_the_first_page() {
    let api = fixture().await;
    let thread = api.clone().linked_thread("invite").await.unwrap();
    assert_eq!(thread.id, "invite");
    assert!(thread.last().invitations[0].cancelled);
    assert_eq!(api.linked_thread("unknown").await.unwrap_err().code, 404);
}

#[tokio::test]
async fn initial_expired_and_incremental_history() {
    let api = fixture().await;
    for from in ["", "expired"] {
        let batch = api
            .clone()
            .sync(from.into(), None, String::new(), vec![])
            .await
            .unwrap();
        assert_eq!(batch.history, "50");
        assert_eq!(batch.expired, from == "expired");
        assert_eq!(batch.next, "next");
        assert_eq!(batch.aliases.len(), 2);
        let t = &batch.threads[0];
        assert!(t.has("Work"));
        assert!(t.has("INBOX"));
        assert_eq!(t.snippet, "A & B");
        assert!(t.last().body.contains("From Gmail"));
        assert_eq!(&*t.last().files[0].data, "YWJj");
    }
    let batch = api
        .sync("50".into(), None, String::new(), vec![])
        .await
        .unwrap();
    assert_eq!(batch.history, "60");
    assert_eq!(batch.gone, ["missing"]);
    assert_eq!(batch.threads[0].last().body, "two");
    assert!(!batch.threads[0].important());
}
#[tokio::test]
async fn gmail_pdf_parts_use_the_attachment_endpoint_only_on_demand() {
    let mut api = fixture().await;
    let thread = api.clone().linked_thread("one").await.unwrap();
    let mut file = thread.last().files[2].clone();
    assert!(file.is_pdf() && file.data.is_empty());
    assert_eq!(file.name, "attachment.pdf");
    api.download(&mut file).await.unwrap();
    assert_eq!(file.data, crate::demo::guide().data);

    for mime in ["application/pdf", "Application/X-PDF; name=Guide"] {
        let data = json!({"id":"t","messages":[{"id":"m","payload":{
            "mimeType":mime, "body":{"data":file.data}
        }}]});
        let thread = decode_thread(&data, &HashMap::new()).unwrap();
        assert_eq!(thread.last().files[0].name, "attachment.pdf");
        assert_eq!(thread.last().files[0].data, file.data);
    }
}

#[tokio::test]
async fn large_images_load_only_when_requested() {
    let mut api = fixture().await;
    let batch = api
        .clone()
        .sync(String::new(), None, String::new(), vec![])
        .await
        .unwrap();
    let mut image = batch.threads[0].last().files[1].clone();
    assert_eq!(image.name, "art.svg");
    assert!(image.data.is_empty());
    api.download(&mut image).await.unwrap();
    assert_eq!(
        B64.decode(image.data.as_bytes()).unwrap(),
        include_bytes!("../../web/mark.svg")
    );
}

#[tokio::test]
async fn queued_undo_resolves_a_new_label_and_ignores_a_deleted_label() {
    let api = fixture().await;
    let op = Operation::Labels(Delta {
        id: "two".into(),
        add: vec![],
        remove: vec!["Work".into(), "Deleted".into()],
    });
    api.apply(Pending { id: uid(), op }, HashMap::new())
        .await
        .unwrap();
}

#[tokio::test]
async fn label_resolution_and_send_followup() {
    let api = fixture().await;
    let op = Operation::Labels(Delta {
        id: "one".into(),
        add: vec!["Work".into()],
        remove: vec!["UNREAD".into()],
    });
    let labels = [("Label_1".into(), "Work".into())].into();
    api.clone()
        .apply(Pending { id: uid(), op }, labels)
        .await
        .unwrap();
    let draft = Draft {
        to: "me@example.org".into(),
        subject: "Test".into(),
        body: "Test".into(),
        ..Draft::default()
    };
    let op = Operation::Deliver {
        draft: Box::new(draft),
        save: false,
        archive: true,
        due: None,
    };
    let delta = api
        .apply(Pending { id: uid(), op }, HashMap::new())
        .await
        .unwrap()
        .unwrap();
    assert_eq!(delta.id, "one");
    assert_eq!(delta.remove, ["INBOX"]);
}
#[test]
fn classify_failures() {
    for code in [0, 408, 429, 500, 503] {
        assert!(
            Failure {
                code,
                message: String::new()
            }
            .retry()
        )
    }
    for code in [400, 403, 404, 409, 422] {
        assert!(
            !Failure {
                code,
                message: String::new()
            }
            .retry()
        )
    }
}

#[test]
fn inline_mail_preserves_image_order_and_quote_depth() {
    let html = r#"<p>Hello</p><img src="cid:logo" alt="Company"><blockquote>First<blockquote>Second</blockquote></blockquote>
        <img src="data:image/png;base64,YWJj" width="42"><img src="https://example.org/banner.png">
        <img src="https://example.org/open" width="1" height="1"><img src="file:///tmp/secret">"#;
    let payload = json!({"mimeType":"multipart/related","parts":[
        {"mimeType":"text/html","body":{"data":B64.encode(html)}},
        {"mimeType":"image/png","headers":[{"name":"Content-ID","value":"<logo>"}],"body":{"data":"YWJj"}}
    ]});
    let data = json!({"id":"thread","messages":[{"id":"one","payload":payload}]});
    let thread = decode_thread(&data, &HashMap::new()).unwrap();
    let m = thread.last();
    let images = m.inline.as_ref().unwrap();
    assert_eq!(images.len(), 3);
    assert_eq!(images[0].line, 1);
    assert!(matches!(images[0].source, ImageSource::Part(0)));
    assert!(matches!(images[1].source, ImageSource::Part(1)));
    assert_eq!(images[1].width, Some(42));
    assert!(matches!(images[2].source, ImageSource::Remote(_)));
    assert!(m.body.contains("Hello\nCompany\n> First\n> > Second"));
}

const INVITE: &str = "BEGIN:VCALENDAR\r\nMETHOD:CANCEL\r\nBEGIN:VEVENT\r\nUID:screening\r\nSUMMARY:Winter\\, screening\r\nDTSTART;TZID=America/New_York:20261216T183000\r\nDTEND;TZID=America/New_York:20261216T220000\r\nLOCATION:https://example.org/place\r\nDESCRIPTION:Doors open early.\\nMore inf\r\n ormation at https://example.org/details\r\nATTENDEE;CN=\"Taylor, Alex\":MAILTO:alex@example.org\r\nORGANIZER:mailto:host@example.org\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n";

#[tokio::test]
async fn detached_html_and_calendar_alternatives_are_resolved_once() {
    let mut api = fixture().await;
    api.authorize().await.unwrap();
    let thread = api.thread("invite", &HashMap::new()).await.unwrap();
    let m = thread.last();
    assert!(!m.incomplete);
    assert!(m.body.contains("Updated registration"));
    assert_eq!(m.files.len(), 2);
    assert_eq!(m.invitations.len(), 1);
    let invite = &m.invitations[0];
    assert_eq!(invite.parts, [0, 1]);
    assert!(invite.cancelled);
    let e = &invite.event;
    assert!(e.id.is_empty());
    assert_eq!(e.title, "Winter, screening");
    assert_eq!(e.guests[0].name, "Taylor, Alex");
    assert_eq!(e.guests[0].email, "alex@example.org");
    assert!(e.guests[1].organizer);
    assert_eq!(
        e.start,
        DateTime::parse_from_rfc3339("2026-12-16T23:30:00Z")
            .unwrap()
            .timestamp()
    );
    assert_eq!(e.end - e.start, 12600);
    assert_eq!(
        e.description,
        "Doors open early.\nMore information at https://example.org/details"
    );
}

#[tokio::test]
async fn a_missing_calendar_part_keeps_the_message_and_allows_a_retry() {
    let mut api = fixture().await;
    api.authorize().await.unwrap();
    let thread = api.thread("partial", &HashMap::new()).await.unwrap();
    let m = thread.last();
    assert!(m.incomplete);
    assert!(m.invitations.is_empty());
    assert_eq!(m.files[0].attachment, "unavailable");
    assert!(!m.layout.as_ref().unwrap().is_empty());
    assert_eq!(m.body, "Invitation");
}

#[test]
fn mime_cancellation_applies_only_to_the_matching_calendar_part() {
    let event = INVITE.replace("METHOD:CANCEL\r\n", "");
    let data = json!({"id":"t","messages":[{"id":"m","payload":{"parts":[
        {"mimeType":"text/calendar", "body":{"data":B64.encode(&event)},
         "headers":[{"name":"Content-Type","value":"text/calendar; method=\"Cancel\"; charset=UTF-8"}]},
        {"mimeType":"text/calendar", "body":{"data":B64.encode(event.replace("UID:screening","UID:another"))}}
    ]}}]});
    let thread = decode_thread(&data, &HashMap::new()).unwrap();
    let cards = &thread.last().invitations;
    assert_eq!(cards.len(), 2);
    assert!(cards[0].cancelled);
    assert!(!cards[1].cancelled);
}

#[test]
fn inline_calendar_duration_date_ranges_and_invalid_files() {
    let calendar = |event: &str| {
        json!({"mimeType":"text/calendar","body":{"data":B64.encode(format!(
            "BEGIN:VCALENDAR\nBEGIN:VEVENT\n{event}\nEND:VEVENT\nEND:VCALENDAR\n"
        ))}})
    };
    let data = json!({"id":"t","messages":[{"id":"m","payload":{"parts":[
        calendar("SUMMARY:Day off\nDTSTART;VALUE=DATE:20260715\nDTEND;VALUE=DATE:20260717"),
        calendar("SUMMARY:Conference\nDTSTART:20260715T150000Z\nDURATION:PT1H30M\nLOCATION:https://meet.google.com/abc\nIMAGE:file:///tmp/x"),
        calendar("DTSTART:not-a-date"),
        calendar("DTSTART;TZID=unknown:20260715T120000")
    ]}}]});
    let thread = decode_thread(&data, &HashMap::new()).unwrap();
    let m = thread.last();
    assert_eq!(m.files.len(), 4);
    assert_eq!(m.invitations.len(), 2);
    let first = &m.invitations[0].event;
    assert!(first.all_day);
    assert_eq!(first.end - first.start, 2 * 86400);
    let second = &m.invitations[1];
    assert_eq!(second.event.end - second.event.start, 5400);
    assert_eq!(second.event.meeting, "https://meet.google.com/abc");
    assert!(second.cover.is_none());
}

#[test]
fn links_and_encoded_text_survive_html_mail() {
    let html = r#"<p>Réseau <a href="https://example.org/?x=1&amp;y=2">view</a></p>
        <a href="javascript:void(0)">never</a><a href="file:///etc/hosts">never</a>
        <script><a href="https://ignored.test">link</a></script>
        <a href="https://example.org/?x=1&amp;y=2">duplicate</a>
        <img src="https://tracking.test/pixel">"#;
    let (raw, _, _) = encoding_rs::WINDOWS_1252.encode(html);
    let payload = json!({"mimeType":"text/html","headers":[{"name":"Content-Type","value":"text/html; charset=windows-1252"}],
        "body":{"data":B64.encode(raw)}});
    let data = json!({"id":"thread","messages":[{"id":"one","payload":payload}]});
    let thread = decode_thread(&data, &HashMap::new()).unwrap();
    let m = thread.last();
    assert!(m.body.contains("Réseau"));
    assert_eq!(m.links, ["https://example.org/?x=1&y=2"]);
    assert!(mime::anchor_urls(html, "https://example.org/?x=1&y=2").is_empty());
}

#[tokio::test]
async fn paged_calendar_and_chat_previews() {
    let api = fixture().await;
    let events = api.clone().calendar(1797724800, 1798329600).await.unwrap();
    assert_eq!(events.len(), 2);
    assert!(events[0].all_day);
    assert_eq!(events[0].color, "#eecc00");
    assert_eq!(events[1].color, "#112233");
    assert_eq!(events[1].meeting, "https://teams.microsoft.com/meet/123");
    let guest = events[1].invitation().unwrap();
    api.clone()
        .rsvp(&events[1].id, &guest.email, "accepted")
        .await
        .unwrap();
    assert_eq!(events[0].title, "Holiday");
    assert_eq!(events[1].end - events[1].start, 1800);
    assert!(!events[1].all_day);
    let previews = api.chats().await.unwrap();
    assert_eq!(previews.len(), 2);
    assert_eq!(previews[0], ("Studio".into(), "The prints arrived.".into()));
    assert_eq!(previews[1].0, "spaces/second");
    assert!(previews[1].1.contains("unavailable"));
}
