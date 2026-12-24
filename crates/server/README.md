# Iridium service

Start the server from the workspace root with `cargo run --locked -p iridium-server`. Use `curl http://localhost:8081/healthz` to check SQLite and HTTP.

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `MAIL_ADDR` | `127.0.0.1:8081` | HTTP listener |
| `MAIL_APP_ORIGIN` | `http://localhost:8081` | Public origin of the web app |
| `MAIL_OAUTH_REDIRECT` | `$MAIL_APP_ORIGIN/v1/auth/google/callback` | The server registers the path from this URL. |
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | Local `.env` | The server uses environment variables first. Missing credentials disable sign-in. |
| `MAIL_DB` | `iridium.db` | SQLite path. Use `:memory:` for a disposable instance. |
| `MAIL_DATA_KEY` | Generated | Base64url encoding of 32 random bytes, without padding |
| `MAIL_WEB` | `dist` | Static web files |
| `MAIL_ALLOWED_ORIGINS` | Empty | Additional HTTP and websocket origins, separated by commas |
| `MAIL_PUBSUB_TOPIC` | Empty | Optional Gmail watch topic in the form `projects/PROJECT/topics/TOPIC` |
| `MAIL_PUBSUB_TOKEN` | Empty | Secret for the push endpoint. An empty value disables push. |

Provide a stable data key through your deployment secret store. For local use, the service generates a key beside a new database. Back up the key separately. Startup checks the key before the worker changes any jobs.

Use one service process per database. The worker recovers interrupted jobs when the service starts. Set the public origin and Google redirect URI to match your deployment. The [hosted API](../../worker/api/README.md) runs on Cloudflare Workers.

## Sign-in and access

The app requests profile, email and Gmail access. It uses Gmail modify for mail and [send-as addresses](https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.settings.sendAs/list). It reads [calendar colors](https://developers.google.com/workspace/calendar/api/v3/reference/colors/get) and the calendar list. It requests calendar event access to [update your RSVP](https://developers.google.com/workspace/calendar/api/v3/reference/events/patch). Reconnect older accounts to grant these permissions. Chat access is read-only.

1. Send `POST /auth/start` with `{}` for web sign-in. For iOS and macOS, use `{"native":true,"redirect":"email.iridium.mail:/oauth/google"}`. Include the active bearer token to link an account.
2. Keep the returned `proof` on the initiating device. Open the returned `url` in the browser.
3. Google returns to the configured callback. The service issues a one-use code. The code expires after five minutes.
4. Send `POST /auth/exchange` with `code` and `proof`. Include the original authorization header when linking accounts.
5. Use the returned session in `Authorization: Bearer SESSION`. Sessions expire after 30 days.

Other desktop clients can supply a loopback HTTP `redirect` with an explicit port. The browser returns to the configured app origin for web sign-in. Only older native clients omit `redirect` and receive a code for manual entry.

## Account API

Use the account ID from the session. The [shared types](../types/src/lib.rs) define the JSON objects. Times use Unix seconds.

| Method and path | Result |
| --- | --- |
| `GET /session` | User ID and ordered accounts |
| `DELETE /session` | Revoke the current session |
| `POST /images` | Load a public HTTPS image on request. Send `{"url":"https://example.org/image.png"}` with a valid session. |
| `PUT /accounts/order` | Move the supplied array of account IDs to the front |
| `DELETE /accounts/{id}` | Disconnect an account and remove its service data |
| `POST /accounts/{id}/access` | Short-lived Google access token and expiry |
| `POST /accounts/{id}/scheduled` | Read the editable draft for one pending or restored send. The request body is the JSON job ID. |
| `GET /accounts/{id}` | Preferences, snippets, jobs and the latest 100 tracking hits |
| `POST /accounts/{id}` | Apply a tagged change such as `{"action":"cancel","id":"job-id"}` |
| `POST /accounts/{id}/links` | Issue a pixel or redirect URL for a message |
| `GET /open/{token}` | Record an open and return an uncached transparent GIF |
| `GET /click/{token}` | Record a click and redirect to the stored HTTP or HTTPS target |

A tracking URL expires after 90 days. The client inserts tracking only when the sender enables read status. Use a public HTTPS origin for tracking.

## Events and jobs

Configure Gmail Pub/Sub delivery at `POST /push?token=SECRET`. Exclude that query string from proxy logs. The worker renews Gmail watches. The app also polls every 45 seconds.

Connect to `/events` for all accounts or `/events?account=ID` for one account. Send the session token as the first websocket text frame. Wait for `ready`. Events identify changes without carrying message bodies. Refresh after a disconnect.

The worker checks the queue every 15 seconds. Use a stable job ID when retrying a schedule or reminder. Cancellation removes the payload and reserves the ID against replay.

Editable sends store the draft and MIME payload together under authenticated encryption. The account snapshot excludes both. Use `reschedule` to change the time and reply condition on a pending job. Use `restore_scheduled` to stop delivery and retain the draft. Both operations check the job state before committing. The client queues `forget_restored` with the local draft and persists both before it requests deletion. A rejected send returns to Drafts. An ambiguous send stays uncertain to prevent automatic duplicates.

The client removes the Gmail inbox label when scheduling a reminder. At the due time, the worker checks thread metadata for replies. It uses Gmail `messages.insert` with the original subject, thread ID, reference headers and the inbox label. The message stays in the account. A stable marker lets the worker detect previous inserts after a restart. The account needs the existing `gmail.modify` scope.

Scheduled messages use base64url MIME. The server encrypts the payload until processing. A schedule without a payload becomes `due`. Auto Drafts use templates and write to Gmail. The app claims a draft before editing it.

Check Gmail before you retry any delivery marked `uncertain`. The worker cannot establish whether Gmail accepted it.
