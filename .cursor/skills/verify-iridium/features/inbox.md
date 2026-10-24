# Inbox list

## Sub-features

- Tabs `Important` and `Other` (active tab uses the accent underline)
- One row per thread: sender, subject, first-line snippet (`rowLine`)
- Demo Important first page: Ada Lovelace / Grace Hopper / Alan Kay; Other: Store / News. `j` past Alan Kay loads Charles Babbage (page 2). Hidden Zephyr is only on a later page.
- `j`/`k` (and arrows) move the cursor; `Tab` / `Shift+Tab` switch Important ↔ Other
- `e` marks done and drops the row from Important; `z` undoes in demo
- `/` search overlay — see [search.md](search.md); empty list shows `no messages`
- `x` toggles selection internally (no glyph is drawn on the row)

## How to get to it (user POV)

From sign-in, press Enter. Or start already signed in with a Gmail token.

## Driving it with tmux

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
"$SCRIPTS/start.sh"
"$SCRIPTS/send.sh" Enter
"$SCRIPTS/snap.sh" important
"$SCRIPTS/send.sh" Tab
"$SCRIPTS/snap.sh" other          # expect Store / Your receipt
"$SCRIPTS/send.sh" Tab
"$SCRIPTS/send.sh" e
"$SCRIPTS/snap.sh" after-done     # Ada Lovelace gone from Important
```

Stable strings: `Important`, `Other`, `Ada Lovelace`, `Notes from Tuesday`, `no messages`, `filter unread` (after `send.sh S` which is Shift+S only if tmux sends `S` — prefer `send.sh` with the exact rune the app sees: `u` is read/unread, filter starred is `shift+s` → `send.sh S`).

## Gotchas

- List load is async (`loadList`). After Enter, wait until `Ada` is visible before asserting.
- `j` on the last loaded row fetches the next page. Wait for `Charles Babbage` (or the next sender) before asserting.
- `g` starts a go-chord; the next key (`i` `o` `s` …) changes split. A stray `g` makes the following key disappear into the chord.
- Status words (`done`, `undo`) replace the footer and are easy to miss in a snap.
- Selection (`x`) has no on-screen mark; do not use it as a visual assert.
