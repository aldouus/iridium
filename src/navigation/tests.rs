use super::*;
use crate::demo;
use iridium_types::Account;
#[cfg(target_arch = "wasm32")]
use wasm_bindgen_test::wasm_bindgen_test as test;

#[test]
fn rune_clicks_and_browser_traversal_use_the_same_route() {
    let mut rt = crate::tests::runtime((1440., 900.));
    let (send, receive) = mpsc::channel();
    rt.state.navigation.changes = Some(receive);
    rt.state.navigation.visit("/".into());
    rt.frame(1. / 60.);
    let id = rt.state.current().unwrap().id.clone();
    rt.click("row-0");
    assert_eq!(
        rt.state.navigation.path,
        format!("/{}/thread/{id}", demo::ME)
    );
    let selected = "/sam@studio.example/search/design/thread/2";
    send.send(selected.into()).unwrap();
    rt.frame(1. / 60.);
    assert!(rt.find("message-0").is_some());
    assert_eq!(rt.state.active, "2");
    rt.click("back");
    assert_eq!(
        rt.state.navigation.path,
        "/sam@studio.example/search/design"
    );
    assert!(rt.find("row-0").is_some());
    send.send(selected.into()).unwrap();
    rt.frame(1. / 60.);
    assert_eq!(rt.state.active, "2");
    assert!(rt.find("message-0").is_some());
}

#[test]
fn leaving_a_linked_reader_reveals_the_result_in_a_long_list() {
    for size in [(390., 500.), (1440., 900.)] {
        let mut rt = crate::tests::runtime(size);
        let template = rt.state.current().unwrap().clone();
        rt.state.mail.threads = (0..50)
            .map(|i| {
                let mut t = template.clone();
                t.id = format!("{i:02}");
                t.messages[0].subject = "Design".into();
                t
            })
            .collect();
        let (send, receive) = mpsc::channel();
        rt.state.navigation.changes = Some(receive);
        send.send("/sam@studio.example/search/design/thread/35".into())
            .unwrap();
        rt.frame(1. / 60.);
        assert_eq!(rt.state.active, "35");
        rt.click("back");
        rt.frame(1. / 60.);
        assert_eq!(rt.state.cursor, 35);
        let (_, y) = rt
            .find("row-35")
            .expect("The linked result should be visible.");
        assert!((60.0..size.1).contains(&y), "Row center is {y} at {size:?}");
    }
}

#[test]
fn hosted_mail_links_open_the_web_app() {
    let mut s = State::demo();
    s.device.endpoint = "https://api.iridium.email/".into();
    assert_eq!(
        s.private_link("2"),
        format!("https://iridium.email/{}/thread/2", demo::ME)
    );
}

#[test]
fn committed_search_and_open_threads_get_stable_links() {
    let mut s = State::demo();
    s.device.endpoint = "https://mail.example.org/".into();
    s.navigation.visit("/".into());
    assert_eq!(s.history_update(), None);
    s.open(0);
    let path = format!("/{}/thread/{}", demo::ME, s.active);
    assert_eq!(s.history_update(), Some((path.clone(), false)));
    assert_eq!(
        s.private_link(&s.active),
        format!("https://mail.example.org{path}")
    );
    s.show(Panel::Search);
    s.input.insert("luma");
    assert_eq!(s.history_update(), None);
    s.submit_search(0);
    let search = format!("/{}/search/luma", demo::ME);
    assert_eq!(s.history_update(), Some((search.clone(), false)));
    s.open_id("2".into());
    let selected = format!("{search}/thread/2");
    assert_eq!(s.history_update(), Some((selected.clone(), false)));
    assert_eq!(
        s.private_link("2"),
        format!("https://mail.example.org{selected}")
    );
    s.show(Panel::Commands);
    assert_eq!(s.history_update(), None);
    s.back();
    s.back();
    assert_eq!(s.history_update(), Some((search, false)));
}

#[test]
fn refresh_waits_for_the_mailbox_then_restores_the_exact_result() {
    let mut s = State::demo();
    s.navigation
        .visit("/sam@studio.example/search/Design%20%2F%20%23a%2Bb/thread/2".into());
    s.net.loading = true;
    assert!(!s.restore_link());
    assert_eq!(s.history_update(), None);
    s.net.loading = false;
    assert!(s.restore_link());
    assert_eq!(s.query, "Design / #a+b");
    assert_eq!(s.folder, Folder::Search);
    assert_eq!(s.current().unwrap().id, "2");
    assert_eq!(s.screen, Screen::Reader);
    assert!(s.mail.recent_searches.is_empty());
    assert_eq!(s.history_update(), None);
    s.back();
    assert_eq!(s.screen, Screen::List);
    assert_eq!(s.current().unwrap().id, "2");
    assert_eq!(s.query, "Design / #a+b");
}

#[test]
fn browser_traversal_keeps_the_result_page_without_new_entries() {
    let mut s = State::demo();
    let (send, receive) = mpsc::channel();
    s.navigation.changes = Some(receive);
    let results = "/sam@studio.example/search/design";
    let detail = format!("{results}/thread/2");
    send.send(results.to_owned()).unwrap();
    assert!(s.poll_navigation());
    assert_eq!(s.folder, Folder::Search);
    s.page = "another-page".into();
    for (path, screen) in [
        (detail.as_str(), Screen::Reader),
        (results, Screen::List),
        (detail.as_str(), Screen::Reader),
    ] {
        send.send(path.to_owned()).unwrap();
        assert!(s.poll_navigation());
        assert_eq!(s.screen, screen);
        assert_eq!(s.page, "another-page");
        assert_eq!(s.current().unwrap().id, "2");
        assert_eq!(s.navigation.path, path);
        assert_eq!(s.history_update(), None);
    }
    send.send("/".into()).unwrap();
    assert!(s.poll_navigation());
    assert_eq!(s.folder, Folder::Important);
    assert!(s.query.is_empty());
}

#[test]
fn account_selection_precedes_opening_a_thread_with_the_same_id() {
    let mut s = State::demo();
    s.device.identity.accounts = vec![Account {
        id: "work".into(),
        email: "sam+work@example.org".into(),
        ..Account::default()
    }];
    s.navigation
        .visit("/SAM%2Bwork@example.org/thread/0".into());
    assert_eq!(s.linked_account().as_deref(), Some("work"));
    assert!(s.restore_link());
    assert_eq!(s.panel, Panel::Accounts);
    assert_eq!(s.screen, Screen::List);
    assert_eq!(s.history_update(), None);
    s.device.account = "work".into();
    s.device.session = "test-only".into();
    s.mail.threads[0].labels.remove("UNREAD");
    assert!(s.restore_link());
    assert_eq!(s.active, "0");
    assert_eq!(
        s.history_update(),
        Some(("/sam%2Bwork@example.org/thread/0".into(), true))
    );
    s.navigation.visit("/nobody@example.org/thread/0".into());
    assert!(s.restore_link());
    assert_eq!(s.panel, Panel::Accounts);
    s.back();
    assert!(!s.restore_link());
    assert!(s.navigation.target.is_none());
}

#[test]
fn pending_thread_download_cannot_replace_a_later_navigation() {
    let mut s = State::demo();
    let thread = s.mail.threads.remove(0);
    let id = thread.id.clone();
    let request = Uuid::new_v4();
    s.follow_link(MailRoute {
        email: demo::ME.into(),
        query: Some("older".into()),
        thread: Some(id.clone()),
    });
    s.navigation.fetch = Some(request);
    s.back();
    s.finish_link(request, Ok(thread.clone()));
    assert_eq!(s.screen, Screen::List);
    assert!(!s.mail.threads.iter().any(|t| t.id == id));
    let next = Uuid::new_v4();
    s.active.clone_from(&id);
    s.screen = Screen::Reader;
    s.navigation.fetch = Some(next);
    s.finish_link(next, Ok(thread));
    assert_eq!(s.current().unwrap().id, id);
    assert!(!s.expanded.is_empty());
    assert!(s.results.contains(&id));
}
