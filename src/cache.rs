use crate::mail::{Mailbox, Thread};
use iridium_types::Identity;
use serde::{Deserialize, Serialize};

/// One atomic write for queued operations, the active draft and the affected conversations.
pub struct Commit {
    metadata: String,
    threads: Vec<(String, Option<String>)>,
}
impl Commit {
    pub fn take(mail: &mut Mailbox) -> Self {
        let metadata = serde_json::to_string(mail).expect("Mailbox metadata");
        let mut ids = std::mem::take(&mut mail.changed);
        let mut threads = Vec::with_capacity(ids.len());
        if !ids.is_empty() {
            for thread in &mail.threads {
                if ids.remove(&thread.id) {
                    threads.push((
                        thread.id.clone(),
                        Some(serde_json::to_string(thread).expect("Thread")),
                    ));
                }
            }
            threads.extend(ids.into_iter().map(|id| (id, None)));
        }
        Self { metadata, threads }
    }
    pub fn retry(self, mail: &mut Mailbox) {
        mail.changed
            .extend(self.threads.into_iter().map(|(id, _)| id));
    }
}

fn restore(
    metadata: Option<String>,
    threads: impl IntoIterator<Item = String>,
) -> Result<Mailbox, ()> {
    let Some(data) = metadata else {
        return Ok(Mailbox::default());
    };
    let mut mail: Mailbox = serde_json::from_str(&data).map_err(|_| ())?;
    for raw in threads {
        let item: Thread = serde_json::from_str(&raw).map_err(|_| ())?;
        if item.id.is_empty() || item.messages.is_empty() {
            return Err(());
        }
        mail.threads.push(item);
    }
    mail.sort();
    Ok(mail)
}

#[derive(Serialize, Deserialize)]
#[serde(remote = "rune::ColorScheme")]
enum Theme {
    System,
    Light,
    Dark,
}

#[derive(Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Device {
    #[serde(skip)]
    pub persistent: bool,
    pub session: String,
    pub account: String,
    pub proof: String,
    pub identity: Identity,
    #[serde(with = "Theme")]
    pub theme: rune::ColorScheme,
    pub hide_side: bool,
    // False for both new devices and settings saved before this preference existed.
    pub block_external_images: bool,
    pub endpoint: String,
}

// The hosted app serves static files separately. Local and self-hosted installs
// continue to use the same origin for the web app and API.
const WEB_ORIGIN: &str = "https://iridium.email";
const API_ORIGIN: &str = "https://api.iridium.email";

// Keep the canonical endpoint as the cache key and tracking URL. The hosted
// browser uses its existing Cloudflare Access session for API calls and events.
pub fn transport_origin(endpoint: &str) -> &str {
    #[cfg(target_arch = "wasm32")]
    if endpoint == API_ORIGIN {
        return "https://iridium.email/api";
    }
    endpoint
}

pub fn web_origin(endpoint: &str) -> &str {
    match endpoint.trim_end_matches('/') {
        API_ORIGIN => WEB_ORIGIN,
        other => other,
    }
}

#[cfg(not(target_arch = "wasm32"))]
pub fn origin() -> String {
    std::env::var("IRIDIUM_BACKEND")
        .unwrap_or_else(|_| {
            option_env!("IRIDIUM_BACKEND")
                .unwrap_or("http://localhost:8081")
                .into()
        })
        .trim_end_matches('/')
        .into()
}
#[cfg(target_arch = "wasm32")]
pub fn origin() -> String {
    let origin = web_sys::window()
        .and_then(|window| window.location().origin().ok())
        .unwrap_or_default();
    if origin == WEB_ORIGIN {
        API_ORIGIN.into()
    } else {
        origin
    }
}

#[cfg(not(target_arch = "wasm32"))]
mod platform {
    use super::{Commit, Mailbox, restore};
    use rusqlite::{Connection, OptionalExtension, params};
    fn schema(db: &Connection) -> Result<(), ()> {
        db.execute_batch(
            "
          PRAGMA secure_delete=ON;
          CREATE TABLE IF NOT EXISTS local(key TEXT PRIMARY KEY,data TEXT NOT NULL);
          CREATE TABLE IF NOT EXISTS favicons(
            domain TEXT PRIMARY KEY, expires INTEGER NOT NULL, data BLOB NOT NULL
          ) WITHOUT ROWID;
          CREATE INDEX IF NOT EXISTS favicon_expiry ON favicons(expires);
          CREATE TABLE IF NOT EXISTS threads(
            account TEXT NOT NULL, id TEXT NOT NULL, data TEXT NOT NULL,
            PRIMARY KEY(account,id)
          ) WITHOUT ROWID;",
        )
        .map_err(|_| ())
    }
    fn open() -> Result<Connection, ()> {
        let home = std::env::var_os("HOME").ok_or(())?;
        let path = std::path::PathBuf::from(home).join("Library/Application Support/Iridium");
        let mut dir = std::fs::DirBuilder::new();
        #[cfg(unix)]
        {
            use std::os::unix::fs::DirBuilderExt;
            dir.mode(0o700);
        }
        dir.recursive(true).create(&path).map_err(|_| ())?;
        let db = Connection::open(path.join("device.db")).map_err(|_| ())?;
        schema(&db)?;
        Ok(db)
    }
    pub fn get(key: &str) -> Result<Option<String>, ()> {
        open()?
            .query_row("SELECT data FROM local WHERE key=?", [key], |r| r.get(0))
            .optional()
            .map_err(|_| ())
    }
    pub fn put(key: &str, data: &str) -> Result<(), ()> {
        if data.is_empty() {
            open()?.execute("DELETE FROM local WHERE key=?", [key])
        } else {
            open()?.execute("INSERT OR REPLACE INTO local VALUES(?,?)", [key, data])
        }
        .map(|_| ())
        .map_err(|_| ())
    }
    fn read_mail(db: &mut Connection, key: &str) -> Result<Mailbox, ()> {
        let tx = db.transaction().map_err(|_| ())?;
        let meta = tx
            .query_row("SELECT data FROM local WHERE key=?", [key], |row| {
                row.get(0)
            })
            .optional()
            .map_err(|_| ())?;
        let mut stmt = tx
            .prepare("SELECT data FROM threads WHERE account=?")
            .map_err(|_| ())?;
        let rows = stmt.query_map([key], |row| row.get(0)).map_err(|_| ())?;
        let records: Vec<String> = rows.collect::<rusqlite::Result<_>>().map_err(|_| ())?;
        drop(stmt);
        tx.commit().map_err(|_| ())?;
        restore(meta, records)
    }
    fn write_mail(db: &mut Connection, key: &str, commit: Option<&Commit>) -> rusqlite::Result<()> {
        let tx = db.transaction()?;
        if let Some(changes) = commit {
            tx.execute(
                "INSERT OR REPLACE INTO local VALUES(?,?)",
                [key, &changes.metadata],
            )?;
            let mut insert = tx.prepare("INSERT OR REPLACE INTO threads VALUES(?,?,?)")?;
            let mut delete = tx.prepare("DELETE FROM threads WHERE account=? AND id=?")?;
            for (id, raw) in &changes.threads {
                if let Some(raw) = raw {
                    insert.execute(params![key, id, raw])?;
                } else {
                    delete.execute([key, id])?;
                }
            }
        } else {
            tx.execute("DELETE FROM local WHERE key=?", [key])?;
            tx.execute("DELETE FROM threads WHERE account=?", [key])?;
        }
        tx.commit()
    }
    pub async fn load(key: &str) -> Result<Mailbox, ()> {
        read_mail(&mut open()?, key)
    }
    pub async fn save(key: &str, value: Option<&Commit>) -> Result<(), ()> {
        write_mail(&mut open()?, key, value).map_err(|_| ())
    }
    fn read_icon(db: &Connection, domain: &str) -> Option<(i64, Vec<u8>)> {
        db.query_row(
            "SELECT expires, data FROM favicons WHERE domain=?",
            [domain],
            |row| Ok((row.get(0)?, row.get(1)?)),
        )
        .ok()
    }
    pub async fn icon(domain: &str) -> Option<(i64, Vec<u8>)> {
        read_icon(&open().ok()?, domain)
    }
    fn write_icon(
        db: &mut Connection,
        domain: &str,
        expires: i64,
        data: &[u8],
    ) -> rusqlite::Result<()> {
        let tx = db.transaction()?;
        tx.execute(
            "INSERT OR REPLACE INTO favicons VALUES(?,?,?)",
            params![domain, expires, data],
        )?;
        tx.execute(
            "DELETE FROM favicons WHERE domain IN
             (SELECT domain FROM favicons ORDER BY expires DESC LIMIT -1 OFFSET ?)",
            [super::ICON_CAPACITY],
        )?;
        tx.commit()
    }
    pub async fn save_icon(domain: &str, expires: i64, data: &[u8]) {
        if let Ok(mut db) = open() {
            let _ = write_icon(&mut db, domain, expires, data);
        }
    }
    #[test]
    fn icons_survive_reopening_and_discard_the_earliest_expiry() {
        let path = std::env::temp_dir().join(format!("iridium-icons-{}.db", crate::mail::uid()));
        {
            let mut db = Connection::open(&path).unwrap();
            schema(&db).unwrap();
            db.execute(
                "WITH RECURSIVE ids(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM ids WHERE n < ?)
                 INSERT INTO favicons SELECT n, n, X'' FROM ids",
                [super::ICON_CAPACITY],
            )
            .unwrap();
            write_icon(&mut db, "icon.org", 10_000, &[1, 2, 3]).unwrap();
            write_icon(&mut db, "missing.org", 9_000, &[]).unwrap();
        }
        let db = Connection::open(&path).unwrap();
        assert_eq!(read_icon(&db, "icon.org"), Some((10_000, vec![1, 2, 3])));
        assert_eq!(read_icon(&db, "missing.org"), Some((9_000, vec![])));
        assert_eq!(read_icon(&db, "2"), None);
        assert_eq!(read_icon(&db, "3"), Some((3, vec![])));
        drop(db);
        std::fs::remove_file(path).unwrap();
    }
    pub fn code() -> Option<String> {
        None
    }
    #[test]
    fn recovery_keeps_unchecked_mail_and_never_repeats_an_interrupted_send() {
        use crate::mail::{Delta, Draft, Operation};
        let mut db = Connection::open_in_memory().unwrap();
        schema(&db).unwrap();
        let mut mail = Mailbox::default();
        mail.merge(crate::demo::mailbox().threads, &[]);
        let count = mail.threads.len();
        let updated = mail.threads[0].clone();
        let removed = mail.threads[1].id.clone();
        mail.history_gap();
        mail.merge(vec![updated.clone()], std::slice::from_ref(&removed));
        mail.enqueue(Operation::Deliver {
            draft: Box::new(Draft {
                body: "Check sent mail".into(),
                ..Draft::default()
            }),
            save: false,
            due: None,
            archive: false,
        });
        mail.sending = Some(mail.queue.front().unwrap().id.clone());
        mail.enqueue(Operation::Labels(Delta {
            id: updated.id.clone(),
            add: vec!["STARRED".into()],
            remove: vec![],
        }));
        write_mail(&mut db, "a", Some(&Commit::take(&mut mail))).unwrap();

        let mut mail = read_mail(&mut db, "a").unwrap();
        assert_eq!(mail.recheck.len(), count - 2);
        assert!(!mail.recheck.contains(&removed));
        assert!(!mail.recheck.contains(&updated.id));
        assert!(mail.recover_interrupted_delivery());
        assert_eq!(mail.failed[0].body, "Check sent mail");
        assert_eq!(mail.queue.len(), 1);
        assert!(matches!(
            mail.queue.front().unwrap().op,
            Operation::Labels(_)
        ));
        write_mail(&mut db, "a", Some(&Commit::take(&mut mail))).unwrap();

        let mut mail = read_mail(&mut db, "a").unwrap();
        assert!(!mail.recover_interrupted_delivery());
        assert_eq!(mail.failed.len(), 1);
        let missing: Vec<_> = mail.recheck.iter().cloned().collect();
        mail.merge(vec![], &missing);
        assert!(mail.recheck.is_empty());
        assert_eq!(mail.threads.len(), 1);
    }

    #[test]
    fn incremental_writes_are_atomic_and_scoped() {
        use crate::mail::{Delta, Draft, Operation};
        let mut db = Connection::open_in_memory().unwrap();
        schema(&db).unwrap();
        let mut mail = Mailbox::default();
        mail.merge(crate::demo::mailbox().threads, &[]);
        let first = Commit::take(&mut mail);
        assert_eq!(first.threads.len(), mail.threads.len());
        write_mail(&mut db, "a", Some(&first)).unwrap();
        write_mail(&mut db, "b", Some(&first)).unwrap();
        let mut mail = read_mail(&mut db, "a").unwrap();
        mail.local_drafts.push(Draft {
            body: "Draft for A".into(),
            ..Draft::default()
        });
        let delta = Commit::take(&mut mail);
        assert!(delta.threads.is_empty());
        write_mail(&mut db, "a", Some(&delta)).unwrap();
        let id = mail.threads[0].id.clone();
        let op = Delta {
            id: id.clone(),
            add: vec!["Work".into()],
            remove: vec![],
        };
        op.apply(&mut mail.threads[0]);
        mail.enqueue(Operation::Labels(op));
        let change = Commit::take(&mut mail);
        assert_eq!(change.threads.len(), 1);
        db.execute_batch(
            "CREATE TEMP TRIGGER fail BEFORE INSERT ON threads
            BEGIN SELECT RAISE(ABORT,'storage unavailable'); END;",
        )
        .unwrap();
        assert!(write_mail(&mut db, "a", Some(&change)).is_err());
        let earlier = read_mail(&mut db, "a").unwrap();
        assert!(earlier.queue.is_empty());
        assert_eq!(earlier.local_drafts[0].body, "Draft for A");
        assert!(!earlier.threads[0].has("Work"));
        change.retry(&mut mail);
        db.execute_batch("DROP TRIGGER fail").unwrap();
        write_mail(&mut db, "a", Some(&Commit::take(&mut mail))).unwrap();
        let saved = read_mail(&mut db, "a").unwrap();
        assert_eq!(saved.queue.len(), 1);
        assert!(saved.threads[0].has("Work"));
        mail.merge(vec![], std::slice::from_ref(&id));
        write_mail(&mut db, "a", Some(&Commit::take(&mut mail))).unwrap();
        assert!(
            read_mail(&mut db, "a")
                .unwrap()
                .threads
                .iter()
                .all(|t| t.id != id)
        );
        write_mail(&mut db, "a", None).unwrap();
        assert!(read_mail(&mut db, "a").unwrap().threads.is_empty());
        let other = read_mail(&mut db, "b").unwrap();
        assert!(other.local_drafts.is_empty());
        assert_eq!(other.threads[0].id, id);
        assert!(!other.threads[0].has("Work"));
    }
}

#[cfg(target_arch = "wasm32")]
mod platform {
    use super::{Commit, Mailbox, restore};
    use js_sys::Array;
    use wasm_bindgen::prelude::*;
    #[wasm_bindgen(inline_js = r#"
    let store;
    function open() {
      return store ||= new Promise((resolve,reject) => {
        const req = indexedDB.open("iridium",1);
        req.onupgradeneeded = () => req.result.createObjectStore("mail");
        req.onsuccess = () => resolve(req.result);
        req.onerror = () => reject(req.error);
      });
    }
    export async function mailStore(key,value,changes) {
      const db = await open();
      return new Promise((resolve,reject) => {
        const tx = db.transaction("mail",value == null ? "readonly" : "readwrite");
        const object = tx.objectStore("mail");
        // A string key stores account metadata. A pair of strings identifies one conversation.
        const range = IDBKeyRange.bound([key],[key,[]]);
        if (value == null) {
          const meta = object.get(key);
          const records = object.getAll(range);
          tx.oncomplete = () => resolve([meta.result, ...records.result]);
        } else {
          if (value === "") {
            object.delete(key);
            object.delete(range);
          } else {
            object.put(value,key);
            for (let i = 0; i < changes.length; i += 2) {
              const id = [key,changes[i]];
              const raw = changes[i+1];
              if (raw == null) object.delete(id);
              else object.put(raw,id);
            }
          }
          tx.oncomplete = () => resolve([]);
        }
        tx.onabort = () => reject(tx.error);
      });
    }
    // Keep the disposable icon cache independent of mailbox transactions and schema versions.
    let icons;
    export async function favicon(domain, expires, data, capacity) {
      const db = await (icons ||= new Promise((resolve, reject) => {
        const req = indexedDB.open("iridium-favicons", 1);
        req.onupgradeneeded = () => {
          req.result.createObjectStore("icons").createIndex("expiry", "expires");
        };
        req.onsuccess = () => resolve(req.result);
        req.onerror = () => reject(req.error);
      }));
      return new Promise((resolve, reject) => {
        const tx = db.transaction("icons", data ? "readwrite" : "readonly");
        const store = tx.objectStore("icons");
        tx.onabort = () => reject(tx.error);
        if (!data) {
          const get = store.get(domain);
          tx.oncomplete = () => resolve(get.result && [get.result.expires, get.result.data]);
          return;
        }
        store.put({expires, data}, domain);
        const count = store.count();
        count.onsuccess = () => {
          let excess = count.result - capacity;
          if (excess <= 0) return;
          const oldest = store.index("expiry").openKeyCursor();
          oldest.onsuccess = () => {
            const cursor = oldest.result;
            if (!cursor) return;
            store.delete(cursor.primaryKey);
            if (--excess > 0) cursor.continue();
          };
        };
        tx.oncomplete = () => resolve();
      });
    }
    export function takeCode() {
      const url = new URL(location.href);
      const code = url.searchParams.has("error") ? "" : url.searchParams.get("code");
      if (code !== null) history.replaceState({}, "", url.pathname);
      return code;
    }
    "#)]
    extern "C" {
        #[wasm_bindgen(catch,js_name=mailStore)]
        async fn store(
            key: &str,
            value: Option<String>,
            changes: Array,
        ) -> Result<JsValue, JsValue>;
        #[wasm_bindgen(js_name=takeCode)]
        pub fn code() -> Option<String>;
        #[wasm_bindgen(catch)]
        async fn favicon(
            domain: &str,
            expires: f64,
            data: Option<js_sys::Uint8Array>,
            capacity: u32,
        ) -> Result<JsValue, JsValue>;
    }
    pub async fn icon(domain: &str) -> Option<(i64, Vec<u8>)> {
        let entry = favicon(domain, 0., None, 0)
            .await
            .ok()?
            .dyn_into::<Array>()
            .ok()?;
        Some((
            entry.get(0).as_f64()? as i64,
            entry.get(1).dyn_into::<js_sys::Uint8Array>().ok()?.to_vec(),
        ))
    }
    pub async fn save_icon(domain: &str, expires: i64, data: &[u8]) {
        let _ = favicon(
            domain,
            expires as f64,
            Some(data.into()),
            super::ICON_CAPACITY,
        )
        .await;
    }
    fn storage() -> Result<web_sys::Storage, ()> {
        web_sys::window()
            .ok_or(())?
            .local_storage()
            .map_err(|_| ())?
            .ok_or(())
    }
    pub fn get(key: &str) -> Result<Option<String>, ()> {
        storage()?.get_item(key).map_err(|_| ())
    }
    pub fn put(key: &str, data: &str) -> Result<(), ()> {
        storage()?.set_item(key, data).map_err(|_| ())
    }
    pub async fn load(key: &str) -> Result<Mailbox, ()> {
        let result = store(key, None, Array::new()).await.map_err(|_| ())?;
        let rows = result.unchecked_into::<Array>();
        restore(
            rows.get(0).as_string(),
            rows.iter()
                .skip(1)
                .map(|v| v.as_string().unwrap_or_default()),
        )
    }
    pub async fn save(key: &str, value: Option<&Commit>) -> Result<(), ()> {
        let rows = Array::new();
        let mut meta = String::new();
        if let Some(update) = value {
            meta.clone_from(&update.metadata);
            for (id, raw) in &update.threads {
                rows.push(&JsValue::from_str(id));
                rows.push(&raw.as_deref().map_or(JsValue::NULL, JsValue::from_str));
            }
        }
        store(key, Some(meta), rows)
            .await
            .map(|_| ())
            .map_err(|_| ())
    }
}
const ICON_CAPACITY: u32 = 2048;
pub use platform::{code, icon, load, save, save_icon};

impl Device {
    pub fn load() -> Self {
        let d: Self = platform::get("iridium")
            .ok()
            .flatten()
            .and_then(|s| serde_json::from_str(&s).ok())
            .unwrap_or_default();
        let mut current = if d.endpoint == origin() {
            d
        } else {
            Self {
                endpoint: origin(),
                ..Self::default()
            }
        };
        current.persistent = true;
        current
    }
    pub fn save(&self) -> Result<(), ()> {
        if !self.persistent {
            return Ok(());
        }
        platform::put("iridium", &serde_json::to_string(self).map_err(|_| ())?)
    }
}
