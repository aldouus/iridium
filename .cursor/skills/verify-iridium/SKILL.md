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

Build once per drive, then give each drive its own tmux session with a fixed size (100×32). `--demo` opens the sample **inbox** (Important / Ada Lovelace). Sign-in is only for a real Gmail start without a token.

Ready string on a fresh `--demo` session is `Important` or `Loading list` (the inbox follows; Ada Lovelace is the first sender once the list arrives).

```bash
"$SCRIPTS/start.sh"
# prints session=… ready=Important evidence=…
```

What it does:

1. `go build -o /tmp/iridium-verify/bin/iridium ./cmd/iridium` from `cli/` (artifacts mounts are often `noexec`; do not put the binary there). Stamps `$IRIDIUM_EVIDENCE_DIR/iridium.rev` with `git rev-parse HEAD`. Override with `IRIDIUM_BIN`.
2. `tmux new-session -d -s iridium-verify-<ts>-<pid> -x 100 -y 32 "exec $BIN --demo"`. Sets `IRIDIUM_CONFIG_DIR` to `$IRIDIUM_EVIDENCE_DIR/config` unless already set. Passes `IRIDIUM_THEME` and `IRIDIUM_THEME_FILE` through.
3. Waits until `tmux capture-pane -p` contains `Important` or `Loading list` (about 15s). On failure it kills the session it created.
4. Writes the session name to `$IRIDIUM_EVIDENCE_DIR/session.name`.

To keep a shell after the process exits (quit / panic / SIGTERM proof):

```bash
IRIDIUM_VERIFY_WRAP=1 "$SCRIPTS/start.sh"
```

Teardown (only that session):

```bash
"$SCRIPTS/stop.sh"
```

## Doctor

Read-only. Exit 0 only if all three hold: binary exists and its rev stamp equals `HEAD`, the named tmux session is alive, and the pane shows the `Important` inbox (or the sign-in sentence if you launched without `--demo`).

```bash
"$SCRIPTS/doctor.sh"
```

Rebuild + restart if doctor complains the rev does not match `HEAD`.

## Drive

Prefer on-screen strings over coordinates. Keys are the frozen map in `cli/internal/keys/keys.go` (help text in `cli/internal/keys/help.go`).

```bash
"$SCRIPTS/send.sh" '?'            # help overlay (j/k pages)
"$SCRIPTS/send.sh" Escape
"$SCRIPTS/send.sh" C-k            # command palette
"$SCRIPTS/send.sh" j              # next row / scroll down in thread / help
"$SCRIPTS/send.sh" k
"$SCRIPTS/send.sh" Tab            # Important ↔ Other
"$SCRIPTS/send.sh" e              # mark done
"$SCRIPTS/send.sh" q              # quit from the list (not compose/search)
"$SCRIPTS/send.sh" C-c            # quit (ctrl+c)
"$SCRIPTS/snap.sh" after-inbox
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

The inbox is ready when the pane contains `Important` and a demo sender such as `Ada Lovelace`.

Test-only env (guarded in `cli/internal/ui`; never for normal users):

| env | effect |
| --- | --- |
| `IRIDIUM_LOAD_DELAY=600ms` | hold `loadList` / `loadThread` / `modify` so loading is capturable |
| `IRIDIUM_FORCE_LOAD_ERR=list` / `thread` / `modify` | fail that async op and show the Error banner |
| `IRIDIUM_FORCE_PANIC=1` | panic from `Init` so recover/restore can be driven |
| `NO_COLOR=1` or `--no-color` | no ANSI color in the pane |

Mapped features: [features/README.md](features/README.md).

### Example: demo inbox

```bash
"$SCRIPTS/start.sh"
"$SCRIPTS/doctor.sh"
"$SCRIPTS/snap.sh" inbox
# first paint is Important / Ada Lovelace — no sign-in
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
- Check side effects that exist: `--demo` mail is in-memory (no mailbox file). Theme/config would appear under `$IRIDIUM_CONFIG_DIR` or `~/.config/iridium/` only if the user saved one — the TUI does not write `config.json` on its own. Compose drafts are `$IRIDIUM_CONFIG_DIR/draft.json`. OAuth tokens would be `$IRIDIUM_CONFIG_DIR/token.json` (or `~/.config/iridium/token.json`); do not use real Google login in cloud verify unless those secrets are present.
- No mocks except the existing `--demo` / `mail.Demo()` boundary.

## Cleanup

`stop.sh` runs `tmux kill-session -t <name-from-session.name>` only. Never `pkill iridium` or kill by process name. Evidence stays.

## Feature map

| Feature | File |
| --- | --- |
| Sign in (Gmail, not `--demo`) | [features/sign-in.md](features/sign-in.md) |
| Inbox list | [features/inbox.md](features/inbox.md) |
| Thread | [features/thread.md](features/thread.md) |
| Help + command palette | [features/help-command.md](features/help-command.md) |
| Compose / reply | [features/compose.md](features/compose.md) |
| Shell (quit, mouse, color, panic) | [features/shell.md](features/shell.md) |
