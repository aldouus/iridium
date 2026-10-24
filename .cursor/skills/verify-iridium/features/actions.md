# List actions (label, move, remind, unsubscribe)

## Sub-features

- `l` prompt applies a user label; reserved names (`starred`, `all`, …) are rejected
- `v` prompt uses the same destination table: `other` / `important` change split, `starred` stars, `reminders` opens the remind picker, `all` / `muted` error
- `y` removes the last label; `[` / `]` remove then move the cursor only if remove succeeds; `shift+y` removes all
- `shift+r` opens Reply all (owner dropped, Cc kept)
- `ctrl+u` (list + palette) opens a confirm overlay with the List-Unsubscribe host; esc cancels; enter POSTs only one-click https
- `h` opens a remind picker (`later today` clamped to today, `tomorrow`, `next week` = next Monday 09:00)

## How to get to it (user POV)

Sign in, stay on the list. Grace Hopper starts with label `compiler`. News (Other) has a one-click List-Unsubscribe to `example.com`. Lists (Other) is mailto-only. Important includes a self-sent `Your notes`.

## Driving it with tmux

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
"$SCRIPTS/start.sh"
"$SCRIPTS/send.sh" Enter
"$SCRIPTS/send.sh" Tab
"$SCRIPTS/send.sh" j                # News
"$SCRIPTS/send.sh" C-u
"$SCRIPTS/snap.sh" unsub-confirm    # unsubscribe + example.com
"$SCRIPTS/send.sh" Escape
"$SCRIPTS/snap.sh" unsub-cancel     # Weekly brief still there
"$SCRIPTS/send.sh" C-u
"$SCRIPTS/send.sh" Enter
"$SCRIPTS/snap.sh" unsubscribed     # News gone, unsubscribe archived
```

Type prompt text as individual keys: `send.sh w o r k`.

## Gotchas

- `ctrl+u` in a thread is half-page-up.
- Demo one-click does not fetch `example.com`; it archives after confirm.
- `[` does not move the cursor if there is no label to remove.
