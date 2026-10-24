# Logout

## Sub-features

- Command palette entry `logout` (alias `sign out`)
- Removes `$IRIDIUM_CONFIG_DIR/token.json` (or `~/.config/iridium/token.json`)
- Returns to the sign-in screen (`Sign in to read your mail.`)
- Works from list or thread (palette is available on both)

## How to get to it (user POV)

From the inbox (or thread), press `ctrl+k`, type `logout`, press Enter.

## Driving it with tmux

Seed a token so the side effect is observable. `--demo` still starts on sign-in.

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
export IRIDIUM_CONFIG_DIR="${IRIDIUM_CONFIG_DIR:-/tmp/iridium-verify-config}"
mkdir -p "$IRIDIUM_CONFIG_DIR"
printf '%s\n' '{"access_token":"verify","refresh_token":"verify","expiry":"2099-01-01T00:00:00Z"}' >"$IRIDIUM_CONFIG_DIR/token.json"
"$SCRIPTS/start.sh"
"$SCRIPTS/send.sh" Enter
# wait until Ada Lovelace is visible
"$SCRIPTS/snap.sh" before-logout
"$SCRIPTS/send.sh" C-k
# send-keys treats a single arg as a key name; type or move, do not send "logout"
"$SCRIPTS/send.sh" j
"$SCRIPTS/send.sh" j
"$SCRIPTS/send.sh" j
"$SCRIPTS/send.sh" j
"$SCRIPTS/snap.sh" palette-logout   # command + logout selected
"$SCRIPTS/send.sh" Enter
"$SCRIPTS/snap.sh" after-logout     # Sign in to read your mail.
test ! -e "$IRIDIUM_CONFIG_DIR/token.json"
```

## Gotchas

- `start.sh` always launches `--demo`; demo mail is in-memory. Logout still deletes the token file.
- Palette filter is case-insensitive (`logout` / `sign out`).
- After logout, Enter on sign-in loads a fresh demo store.
