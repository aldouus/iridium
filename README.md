# Iridium

A keyboard-first, offline-capable Gmail client. The mailbox lives on the device. Gmail is the network source of truth; local SQLite is the source of truth for the UI.

## Layout

| Path | Contents |
| --- | --- |
| [backend/](./backend/) | Go/Gin API + websocket feed |
| [cli/](./cli/) | Terminal client |

## Install

Go 1.26+ from source:

```bash
(cd cli && go install ./cmd/iridium)
(cd backend && go build -o "$(go env GOPATH)/bin/iridium-server" ./cmd/server)
```

Or take a release archive for linux/darwin amd64 or arm64 and put `iridium` (and `iridium-server`, if you want the API) on your `PATH`. Confirm the build:

```bash
iridium --version
# also accepted: iridium version
```

Unstamped `go run` / `go install` builds stay on `dev` unless the module version is set; commit and date fall back to Go build info when `-ldflags` left the defaults. Release binaries inject version, commit, and build date via `-ldflags`.

## Release

[GoReleaser](https://goreleaser.com) builds `iridium` and `iridium-server` for linux and darwin (amd64, arm64) plus checksums. Snapshot only — this does not publish, tag, or upload:

```bash
goreleaser release --snapshot --clean
```

Artifacts land in `dist/`.

## Accounts

- Gmail / Google Workspace first.
- Multiple accounts per user. No unified inbox. Switch with `Ctrl+1..9` (Mac) / `Alt+1..9` (Windows). Add each account per device.
- Aliases, send-as, and Gmail delegation.

## Constraints

1. **Mailbox is local-first.** OAuth tokens and user-owned feature data (snippets, comments, read-status pixels, reminders) live on our servers. Message bodies do not, except threads sent to the Auto Drafts worker.
2. **Auto Drafts are server-side.** The client never calls an LLM. A backend worker writes a Gmail draft; the local cache picks it up like any other draft.
3. **One code path online and offline.** Optimistic modifiers. Persist later. Retry. Roll back only on permanent failure.
4. **Every action has a keybind.** Command palette teaches; it is not the primary UI.
5. **No customizable shortcuts in v1.** Document the map; ship it frozen.
