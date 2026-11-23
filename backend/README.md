# Mail backend

Small Gin API for the Iridium client. The mailbox stays on the device. This process holds Google OAuth sessions, connected accounts, reminders, snippets, Auto Draft jobs, personalization, tracking pixels, scheduled-send metadata, and a **websocket feed**.

```
cmd/server            wiring + graceful shutdown
internal/auth         sessions + multi-account linking (Google is a seam)
internal/googleoauth  real Google adapter
internal/gmail        send + drafts.create
internal/worker       reminders, outbox, Auto Drafts, expiry purge
internal/domain       types
internal/store        persistence seam (sqlite default, memory for tests)
internal/secret       optional AES-GCM box for tokens at rest
internal/realtime     account-scoped event hub
internal/httpapi      gin adapters
internal/config       env
```

The hub drops events when a subscriber is slow rather than blocking publishers.

## Run

Create an OAuth client in Google Cloud (Web application). Authorized redirect:

`http://localhost:8081/v1/auth/google/callback`

Enable **Gmail API**, **Google Calendar API**, and **Google Chat API**. Add your Google account as a test user while the app is in testing.

Consent asks for Gmail (`modify` + settings), full Calendar, and user Chat (spaces, messages, memberships, reactions, read state). These are restricted scopes — Google will require verification before production. The list lives in `internal/auth/scopes.go`.

```bash
cd backend
export GOOGLE_CLIENT_ID=...
export GOOGLE_CLIENT_SECRET=...
export MAIL_OAUTH_REDIRECT=http://localhost:8081/v1/auth/google/callback
export MAIL_APP_ORIGIN=http://localhost:5173
# optional
export MAIL_ADDR=:8081
export MAIL_DB=mail.db
export MAIL_DATA_KEY=...          # encrypts Google tokens at rest
export MAIL_PUBSUB_TOKEN=...      # required for POST /gmail/pubsub
export MAIL_ALLOWED_ORIGINS=...   # extra CORS origins, comma-separated
go test ./...
go run ./cmd/server
```

`MAIL_ALLOW_ANY_ORIGIN` and `MAIL_PUBSUB_OPEN` stay off unless you set them. Do not enable them outside tests.

## Auth

1. `GET /v1/auth/google` — sign in (creates a user + first account). `?redirect=http://127.0.0.1:<port>/callback` sends the exchange code to a loopback instead of `$MAIL_APP_ORIGIN`. Anything that is not loopback http is rejected.
2. Google redirects to `/v1/auth/google/callback`
3. We set an HttpOnly `mail_session` cookie (`Secure` when `MAIL_APP_ORIGIN` is https) and redirect to the loopback or `$MAIL_APP_ORIGIN?code=...`
4. `POST /v1/auth/exchange` `{"code":"..."}` — one-time swap for the session token
5. `GET /v1/auth/google?intent=add` with the session — connect another Google account
6. `GET /v1/accounts` / `GET /v1/me` — list connected mailboxes
7. `PUT /v1/accounts/order` `{"emails":["work@","home@"]}` — Ctrl+1..9 order (omitted accounts stay, appended)
8. `DELETE /v1/accounts/:email` — disconnect
9. `POST /v1/auth/logout` — session only; works even with no connected accounts

OAuth failures redirect to `$MAIL_APP_ORIGIN?error=oauth_failed` (Google's own `error` query is passed through). Session tokens in the query string are accepted only on `/v1/ws`.

API calls: `Authorization: Bearer <session>` and optional `X-Account-Id: you@gmail.com`.  
If `X-Account-Id` is omitted, the first connected account is used. A session cannot act on an account it does not own.

Websocket: `GET /v1/ws?token=<session>` listens on **all** connected accounts.  
`GET /v1/ws?token=<session>&account=you@gmail.com` listens on one.

Tokens stay on the server. `GET /v1/token` returns a short-lived access token for the selected account and never the refresh token. Refresh is `auth.Service.Token`. If `MAIL_PUBSUB_TOPIC` is set (`projects/…/topics/…`), that call also registers `users.watch` so `POST /gmail/pubsub` can wake the client.

## Realtime

Events are wakeups, not bodies:

| type | meaning |
| --- | --- |
| `mail.history` | Gmail push — client should `history.list` |
| `reminder.fired` | reminder due |
| `autodraft.ready` | draft job finished |
| `open.recorded` | tracking pixel or link hit |
| `outbox.changed` | scheduled send created, due, or sent |

Gmail Pub/Sub → `POST /gmail/pubsub?token=$MAIL_PUBSUB_TOKEN`. Denied if the token is missing.

## Workers

Every 15s the process:

- fires due reminders
- sends due outbox items that include RFC 2822 `raw` (otherwise marks them `due` for the client)
- writes pending Auto Drafts to Gmail via `drafts.create` (placeholder MIME until a real generator is wired)
- purges expired sessions, OAuth state, exchange codes, and open tokens

Failed send/draft jobs are marked `failed` so they do not retry forever.

## Routes

| method | path |
| --- | --- |
| GET | `/healthz` |
| GET | `/v1/auth/google` |
| GET | `/v1/auth/google/callback` |
| POST | `/v1/auth/exchange` |
| POST | `/v1/auth/logout` |
| GET | `/v1/me` |
| GET | `/v1/token` short-lived Gmail access token |
| GET | `/v1/ws` |
| GET/PUT/DELETE | `/v1/accounts` |
| GET/POST/DELETE | `/v1/reminders` |
| GET/POST/PUT/DELETE | `/v1/snippets` |
| GET | `/v1/auto-drafts` |
| POST | `/v1/auto-drafts/refresh` |
| GET/PUT | `/v1/personalization` |
| GET/POST/DELETE | `/v1/outbox` |
| GET | `/v1/opens` |
| POST | `/v1/opens/tokens` |
| GET | `/o/:token` pixel |
| GET/POST | `/c/:token` click (302 to `target_url`) |
| POST | `/gmail/pubsub` |

## Deploy

The process has to stay up: reminders, scheduled mail, and the websocket all run in this binary, and `mail.db` is a file. One Fly machine with a volume matches that.

```bash
fly volumes create iridium_data --region iad --size 1
fly secrets set MAIL_SESSION_SECRET=... GOOGLE_CLIENT_ID=... GOOGLE_CLIENT_SECRET=... MAIL_DATA_KEY=...
# optional push: MAIL_PUBSUB_TOPIC=projects/.../topics/... MAIL_PUBSUB_TOKEN=...
fly deploy
```

`fly.toml` keeps the machine running and mounts the volume at `/data`. The CLI is the client (`IRIDIUM_BACKEND=https://<app>.fly.dev`). Sign-in uses a loopback redirect, so there is no separate web app. Set `MAIL_APP_ORIGIN` only if something other than the CLI starts OAuth. Tracking pixels and click links use that same backend origin, which recipients can reach only when it is public.
