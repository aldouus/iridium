# Agent notes

Two Go modules: `backend/` (`module mail`) and `cli/` (`module iridium`). Both require **Go 1.26+**. SQLite is `modernc.org/sqlite` (no CGO). There is no Makefile and no golangci-lint; `go vet` is the lint.

## Build / test / lint

```bash
(cd backend && go test ./... && go vet ./... && go build ./...)
(cd cli && go test ./... && go vet ./... && go build ./...)
```

## Run

```bash
# API — listens on :8081; /healthz works without Google secrets
(cd backend && go run ./cmd/server)

# TUI — --demo still opens the sign-in screen; Enter (or a) loads sample mail
(cd cli && go run ./cmd/iridium --demo)
```

## Verify UI changes

After changing the TUI (or anything the user can see in the terminal), drive the real binary with [`.cursor/skills/verify-iridium/SKILL.md`](.cursor/skills/verify-iridium/SKILL.md). Build once, start an isolated tmux session, doctor, drive a mapped feature with the helper scripts, keep the evidence directory, then stop only the session you started.

## Optional secrets (names only)

`GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `MAIL_DATA_KEY`, `MAIL_PUBSUB_TOKEN`

Other env (not secrets): `MAIL_ADDR`, `MAIL_DB`, `MAIL_OAUTH_REDIRECT`, `MAIL_APP_ORIGIN`, `MAIL_ALLOWED_ORIGINS`, `MAIL_ALLOW_ANY_ORIGIN`, `MAIL_PUBSUB_OPEN`, `IRIDIUM_CONFIG_DIR`, `IRIDIUM_THEME`, `IRIDIUM_THEME_FILE`, `IRIDIUM_DEMO`.
