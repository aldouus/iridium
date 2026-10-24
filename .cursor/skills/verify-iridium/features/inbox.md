# Inbox list

## Sub-features

- Tabs `Important` and `Other` (active tab uses the accent underline)
- One row per thread: sender, subject, first-line snippet (`rowLine`)
- Demo Important: Ada Lovelace / Grace Hopper / Alan Kay; Other: Store / News
- `j`/`k` (and arrows) move the cursor; `Tab` / `Shift+Tab` switch Important ↔ Other
- `e` marks done and drops the row from Important; `z` undoes in demo
- `/` search overlay (`/` + query at the bottom); empty list shows `no messages`
- `x` toggles selection internally (no glyph is drawn on the row)
- Async loads show `Loading list…` (and a spinner) until rows arrive; failures show `Error` plus the reason

## How to get to it (user POV)

`iridium --demo` first-paints this screen. Without `--demo`, sign in first.

## Driving it with tmux

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
"$SCRIPTS/start.sh"
"$SCRIPTS/snap.sh" important
"$SCRIPTS/send.sh" Tab
"$SCRIPTS/snap.sh" other          # expect Store / Your receipt
"$SCRIPTS/send.sh" Tab
"$SCRIPTS/send.sh" e
"$SCRIPTS/snap.sh" after-done     # Ada Lovelace gone from Important
```

To capture the loading frame, start with a delay:

```bash
IRIDIUM_LOAD_DELAY=600ms "$SCRIPTS/start.sh"
"$SCRIPTS/snap.sh" loading        # Loading list…
```

Forced list error:

```bash
IRIDIUM_FORCE_LOAD_ERR=list "$SCRIPTS/start.sh"
"$SCRIPTS/snap.sh" list-error     # Error  couldn't load list
```

Stable strings: `Important`, `Other`, `Ada Lovelace`, `Notes from Tuesday`, `no messages`, `filter unread` (after `send.sh S` which is Shift+S only if tmux sends `S` — prefer `send.sh` with the exact rune the app sees: `u` is read/unread, filter starred is `shift+s` → `send.sh S`).

## Gotchas

- List load is async (`loadList`). After start (or Tab), wait until `Ada` / `Store` is visible before asserting, unless you are capturing the loading frame.
- `g` starts a go-chord; the next key (`i` `o` `s` …) changes split. A stray `g` makes the following key disappear into the chord.
- Status words (`done`, `undo`) replace the footer and are easy to miss in a snap.
- Selection (`x`) has no on-screen mark; do not use it as a visual assert.
- `q` quits from this screen. Do not send `q` unless you intend to exit.
