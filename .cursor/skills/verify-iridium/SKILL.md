---
name: verify-iridium
description: >-
  Drive the Iridium Charmbracelet TUI (cli/cmd/iridium) in a real tmux PTY and
  capture proof. Use after any change to the terminal client — screens, keys,
  themes, overlays, compose, or list/thread views — and whenever a cloud agent
  needs to show the app actually runs.
---

# Verify Iridium (TUI)

Drive the **real** `iridium` binary. Do not mock Bubble Tea. The only existing external boundary is Gmail OAuth / the Gmail API; `--demo` uses the in-process sample store in `cli/internal/mail/demo.go` and never needs Google secrets.

Scripts live in `.cursor/skills/verify-iridium/scripts/`. Run them from any cwd.

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
```

Evidence defaults to `/opt/cursor/artifacts/verify-iridium` (`IRIDIUM_EVIDENCE_DIR` overrides). That directory is never deleted by `stop.sh`.

## Launch

Build once per drive, then give each drive its own tmux session with a fixed size (100×32). `--demo` still opens **sign-in**, not the inbox (`cli/internal/ui/app.go` `Run`: demo sets the store but `signed` stays false).

Ready string on a fresh session:

`Sign in to read your mail.`

```bash
"$SCRIPTS/start.sh"
# prints session=… ready=Sign in to read your mail. evidence=…
```

What it does:

1. `go build -o /tmp/iridium-verify/bin/iridium ./cmd/iridium` from `cli/` (artifacts mounts are often `noexec`; do not put the binary there). Stamps `$IRIDIUM_EVIDENCE_DIR/iridium.rev` with `git rev-parse HEAD`. Override with `IRIDIUM_BIN`.
2. `tmux new-session -d -s iridium-verify-<ts>-<pid> -x 100 -y 32 "exec $BIN --demo"`.
3. Waits until `tmux capture-pane -p` contains `Sign in to read your mail.`
4. Writes the session name to `$IRIDIUM_EVIDENCE_DIR/session.name`.

Teardown (only that session):

```bash
"$SCRIPTS/stop.sh"
```

## Doctor

Read-only. Exit 0 only if all three hold: binary exists and its rev stamp equals `HEAD`, the named tmux session is alive, and the pane shows the sign-in sentence or the `Important` inbox tab.

```bash
"$SCRIPTS/doctor.sh"
```

Rebuild + restart if doctor complains the rev does not match `HEAD`.

## Drive

Prefer on-screen strings over coordinates. Keys are the frozen map in `cli/internal/keys/keys.go` (help text in `cli/internal/keys/help.go`).

```bash
"$SCRIPTS/send.sh" Enter          # open / confirm
"$SCRIPTS/send.sh" a              # sign-in button (same as Enter on that screen)
"$SCRIPTS/send.sh" '?'            # help overlay
"$SCRIPTS/send.sh" Escape
"$SCRIPTS/send.sh" C-k            # command palette
"$SCRIPTS/send.sh" j              # next row / scroll down in thread
"$SCRIPTS/send.sh" k
"$SCRIPTS/send.sh" Tab            # Important ↔ Other
"$SCRIPTS/send.sh" e              # mark done
"$SCRIPTS/send.sh" C-c            # quit (ctrl+c)
"$SCRIPTS/snap.sh" after-signin
```

`send.sh` is `tmux send-keys -t "$session"` plus a short settle sleep. `snap.sh <label>` writes:

| file | what |
| --- | --- |
| `snaps/NN-label.txt` | plain pane (`capture-pane -p`) — assert on this |
| `snaps/NN-label.ansi` | ANSI pane (`capture-pane -p -e`) |
| `snaps/NN-label.html` | monospace `<pre>` of the text (for screenshots) |
| `snaps/NN-label.aha.html` | color ANSI via `aha` when installed |
| `snaps/NN-label.png` | headless Chrome screenshot of the `<pre>` HTML (if Chrome is on the VM) |

If Chrome is missing, text + ANSI are enough; say so in the evidence note. Do not block a verify on PNG. Assert on `.txt` strings, not on PNG pixels.

After sign-in, the inbox is ready when the pane contains `Important` and a demo sender such as `Ada Lovelace`.

Mapped features: [features/README.md](features/README.md).

### Example: sign-in → inbox (demo)

```bash
"$SCRIPTS/start.sh"
"$SCRIPTS/doctor.sh"
"$SCRIPTS/snap.sh" sign-in
"$SCRIPTS/send.sh" Enter
# wait for Important (start.sh already waited for sign-in; poll via snap or doctor)
"$SCRIPTS/doctor.sh"
"$SCRIPTS/snap.sh" inbox
# confirm side effect: none on disk for --demo (in-memory store). Config is not rewritten.
"$SCRIPTS/stop.sh"
ls /opt/cursor/artifacts/verify-iridium/snaps
```

## Evidence

Keep proof in `$IRIDIUM_EVIDENCE_DIR` (default `/opt/cursor/artifacts/verify-iridium`):

- `iridium.rev` (binary lives at `/tmp/iridium-verify/bin/iridium`)
- `session.name`
- `snaps/*`

Standards:

- Drive the real user path (keys a person would press).
- Capture the screen **before** and **after** the action.
- Check side effects that exist: `--demo` mail is in-memory (no mailbox file). Theme/config would appear under `$IRIDIUM_CONFIG_DIR` or `~/.config/iridium/` only if the user saved one — the TUI does not write `config.json` on its own. OAuth tokens would be `$IRIDIUM_CONFIG_DIR/token.json` (or `~/.config/iridium/token.json`); do not use real Google login in cloud verify unless those secrets are present.
- No mocks except the existing `--demo` / `mail.Demo()` boundary.

## Cleanup

`stop.sh` runs `tmux kill-session -t <name-from-session.name>` only. Never `pkill iridium` or kill by process name. Evidence stays.

## Feature map

| Feature | File |
| --- | --- |
| Sign in (demo) | [features/sign-in.md](features/sign-in.md) |
| Inbox list | [features/inbox.md](features/inbox.md) |
| Thread | [features/thread.md](features/thread.md) |
| Help + command palette | [features/help-command.md](features/help-command.md) |
| Compose / reply | [features/compose.md](features/compose.md) |
| Logout | [features/logout.md](features/logout.md) |
