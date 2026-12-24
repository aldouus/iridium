-- Apply after crates/server/src/schema.sql. A scheduled payload can exceed
-- D1's row size. Store only its random R2 prefix in jobs.raw. The initial
-- lease also covers a process crash between the upload and the job insert.
CREATE TABLE IF NOT EXISTS garbage (
  prefix TEXT PRIMARY KEY,
  expires INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS garbage_expiry ON garbage(expires);
CREATE INDEX IF NOT EXISTS mailbox_queue ON jobs(account,state,due);
CREATE INDEX IF NOT EXISTS session_expiry ON sessions(expires);
CREATE INDEX IF NOT EXISTS grants_expiry ON grants(expires);
CREATE INDEX IF NOT EXISTS challenges_expiry ON challenges(expires);
CREATE INDEX IF NOT EXISTS links_expiry ON links(expires);
CREATE TRIGGER IF NOT EXISTS payload_saved AFTER INSERT ON jobs
WHEN typeof(new.raw)='text'
BEGIN
  DELETE FROM garbage WHERE prefix = new.raw;
END;
CREATE TRIGGER IF NOT EXISTS payload_removed AFTER UPDATE OF raw ON jobs
WHEN typeof(old.raw)='text' AND new.raw IS NULL
BEGIN
  INSERT OR IGNORE INTO garbage VALUES(old.raw,unixepoch());
END;
CREATE TRIGGER IF NOT EXISTS account_removed AFTER DELETE ON jobs
WHEN typeof(old.raw)='text'
BEGIN
  INSERT OR IGNORE INTO garbage VALUES(old.raw,unixepoch());
END;
