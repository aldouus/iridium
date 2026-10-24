# Inbox list

## Sub-features

- Tabs `Important` and `Other` (active tab is bold/underline in the default foreground)
- One row per thread at any width: sender, subject, first-line snippet (`listRow`)
- Leading gutter: `>` cursor, `x` selected, `*` starred, `N` unread (works without color)
- Demo Important: Ada Lovelace / Grace Hopper / Alan Kay; Other: Store / News
- `j`/`k` (and arrows) move the cursor; `Tab` / `Shift+Tab` switch Important ↔ Other
- `e` marks done and drops the row from Important; `z` undoes in demo
- `/` search overlay (`/` + query at the bottom); empty list shows `no messages`
- `x` / `J` (Shift+j) / `K` (Shift+k) / `ctrl+a` toggle selection and draw `x` on the row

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

Stable strings: `Important`, `Other`, `Ada Lovelace`, `Notes from Tuesday`, `no messages`, `filter unread` (after `send.sh S`). Range-select is a single capital letter: `send.sh J` / `send.sh K` (not the string `shift+j`).

## Gotchas

- List load is async (`loadList`). After Enter, wait until `Ada` is visible before asserting.
- `g` starts a go-chord; the next key (`i` `o` `s` …) changes split. A stray `g` makes the following key disappear into the chord.
- Status words (`done`, `undo`) replace the footer and are easy to miss in a snap.
- After `x`, the current row gutter contains `x`. Unread rows show `N`; Grace Hopper is starred (`*`).
- Rows must stay one terminal line; assert Ada / Grace / Alan each appear once and the following line is not a leftover `…`.
