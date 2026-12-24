# Hosted API

The `iridium-api` Worker serves `api.iridium.email`. The web Worker calls it through the `API` service binding. The native app connects to the API domain. The [HTTP interface](../../crates/server/README.md) also applies to the local Rust server.

The web Worker owns the custom domain `iridium.email`. The API Worker uses the route `api.iridium.email/*`. Keep the API DNS record proxied while this route is active. The Worker handles every API path without an origin server.

## Storage and delivery

- D1 stores account records, encrypted Google credentials, hashed sessions, settings, tracking records and jobs. The Worker uses the [shared SQLite schema](../../crates/server/src/schema.sql).
- The private R2 bucket stores encrypted message and editor chunks. Each job holds a random prefix. Database triggers mark uploads and deleted jobs for cleanup.
- A Durable Object coordinates token refresh, WebSocket updates and scheduled work for each account. A single alarm wakes it at the earliest deadline.
- A five-minute cron trigger recovers missing alarms, expires credentials and links, and deletes unused objects. Delivery runs even when all clients are closed.

The database claim reserves a job before Gmail receives a request. An interrupted send becomes `uncertain`. Check Gmail before you retry it. A reminder uses a unique header to prevent a second insertion.

## Deploy an update

Run these commands from the repository root. Use the Cloudflare account that owns the configured domain and database.

```sh
npm ci --prefix worker/api
npm test --prefix worker/api
scripts/wrangler deploy --config worker/api/wrangler.jsonc --dry-run
scripts/wrangler deploy --config worker/api/wrangler.jsonc
scripts/deploy-web
```

The test suite uses isolated local storage and simulated Google responses. Wrangler can warn that local secrets are missing. The test runner supplies temporary values.

Keep these secrets in the API Worker. Never put them in the web Worker or the mobile app.

| Secret | Purpose |
| --- | --- |
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | Google OAuth client |
| `MAIL_DATA_KEY` | Existing 32-byte encryption key in unpadded base64url format |
| `MAIL_PUBSUB_TOKEN` | Optional secret for Gmail push notifications |

Use `scripts/wrangler secret put NAME --config worker/api/wrangler.jsonc` to enter a secret interactively. Preserve the original data key in a separate secure backup. A new key cannot decrypt existing accounts.

Use `MAIL_PUBSUB_TOPIC` only with a configured Gmail topic and authenticated push endpoint. Without this option, devices poll Gmail and receive Iridium updates over WebSockets.

## Provision storage

For a separate installation, create an empty D1 database and a private R2 bucket. Replace the database ID, resource names, app origin, callback URL and domain in the configuration. Apply both schema files before the first deployment.

```sh
scripts/wrangler d1 execute iridium-mail --config worker/api/wrangler.jsonc --remote --file crates/server/src/schema.sql
scripts/wrangler d1 execute iridium-mail --config worker/api/wrangler.jsonc --remote --file worker/api/queue.sql
```

A migration must include the original `vault` row and matching key. For a fresh installation, initialize a blank SQLite database with the Rust service and the same key. Import its `vault` row into the empty D1 database. The health check decrypts this row.

## Verify a release

1. Check the Worker versions and custom domains.
2. Request `/healthz` through an authorized API connection. Expect HTTP 200 and `ok`.
3. Request `/session` without an Iridium token. Expect HTTP 401 after Access authenticates the connection.
4. Verify the account list and live updates with a test session.
5. Check pending jobs before you change the active scheduler.

Cloudflare Access runs before the Worker. A login redirect indicates that the client needs an Access session. The web app uses the same origin for requests and WebSockets. The API Worker still verifies the Iridium session and account owner.

On iOS and macOS, Iridium opens an Access sign-in window when `https://api.iridium.email` requires it. The app sends the Access cookie only to that host for API requests and live updates. It still uses the Iridium token for the account.

Google returns to the HTTPS callback on the API. The Worker then redirects the browser to the web app or the native client. The client exchanges the code automatically.

External tracking requests and Google push notifications need a policy that permits those clients. The scheduler uses internal bindings and does not require an interactive Access session.

For a code rollback, use the previous Worker version with the same bindings and secrets. Keep D1 and R2 together. Never run a second delivery service against an old database copy. Check current jobs before you restore a database backup.
