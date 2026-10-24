# Shell: quit, mouse, color, panic

## Sub-features

- `q` on the list (no overlay, not a go-chord) quits. `ctrl+c` still quits everywhere except while it is a typed key
- `q` in compose, search (`/`), or a prompt inserts the letter
- Mouse: left-click a list row opens it; wheel moves the list cursor / scrolls help and the thread
- `NO_COLOR=1` or `--no-color` forces an ASCII color profile (no color escapes in `capture-pane -e`)
- Panic and SIGTERM/SIGINT restore the terminal. Panic prints `Caught … panic` / `iridium: panic`; signals print `iridium: received … (terminal restored)`
- Test-only `IRIDIUM_FORCE_PANIC=1` panics from `Init` (guarded)

## How to get to it (user POV)

`--demo` inbox. Press `q`, click a row, or export `NO_COLOR=1`.

## Driving it with tmux

### `q` quits (and stty is sane)

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
IRIDIUM_VERIFY_WRAP=1 "$SCRIPTS/start.sh"
"$SCRIPTS/snap.sh" before-quit
"$SCRIPTS/send.sh" q
sleep 0.4
"$SCRIPTS/snap.sh" after-quit      # IRIDIUM_EXIT and stty echo
```

### Mouse click opens a thread

SGR press/release at 1-based column 5, row 3 (header is row 1; first list row is row 2 — use row 3 if the first data row sits there):

```bash
"$SCRIPTS/start.sh"
session="$(cat "${IRIDIUM_EVIDENCE_DIR:-/opt/cursor/artifacts/verify-iridium}/session.name")"
tmux send-keys -t "$session" -l $'\033[<0;5;3M'
tmux send-keys -t "$session" -l $'\033[<0;5;3m'
sleep 0.2
"$SCRIPTS/snap.sh" after-click     # Notes from Tuesday
```

### NO_COLOR

```bash
NO_COLOR=1 "$SCRIPTS/start.sh"
"$SCRIPTS/snap.sh" no-color
# assert the .ansi file has no CSI color (e.g. no $'\033[38' / $'\033[3')
```

### Forced panic

```bash
IRIDIUM_VERIFY_WRAP=1 IRIDIUM_FORCE_PANIC=1 "$SCRIPTS/start.sh" || true
# pane should leave alt screen, print panic, show IRIDIUM_EXIT and echo
"$SCRIPTS/snap.sh" after-panic
```

### SIGTERM

```bash
IRIDIUM_VERIFY_WRAP=1 "$SCRIPTS/start.sh"
pid="$(tmux list-panes -t "$(cat "${IRIDIUM_EVIDENCE_DIR:-/opt/cursor/artifacts/verify-iridium}/session.name")" -F '#{pane_pid}')"
# child is iridium when wrap uses bash -lc
kill -TERM "$(pgrep -P "$pid" -f iridium | head -n1 || echo "$pid")"
sleep 0.4
"$SCRIPTS/snap.sh" after-term      # terminal restored / echo
```

## Gotchas

- Default `start.sh` `exec`s the binary; the pane dies on quit. Use `IRIDIUM_VERIFY_WRAP=1` when you need the after-exit shell.
- Mouse sequences must be sent with `send-keys -l` (literal). Plain `send.sh` will not emit SGR mouse.
- `q` after `/` is a search character.
