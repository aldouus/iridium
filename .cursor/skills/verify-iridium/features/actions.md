# List actions (label, move, remind, unsubscribe)

## Sub-features

- `l` prompt applies a label; the name shows on the row (`Ada` + `work`)
- `v` prompt moves: `other` / `important` change split; any other name labels and archives
- `y` removes the last label; `[` / `]` remove and move the cursor; `shift+y` removes all
- `shift+r` opens Reply all for the current row (also `enter` in a thread)
- `ctrl+u` unsubscribes when `List-Unsubscribe` is present (demo `News`); archives + mutes
- `h` opens a remind picker (`later today`, `tomorrow`, `next week`); the chosen `Mon 15:04` shows on the row under `g h`

## How to get to it (user POV)

Sign in, stay on the list. Grace Hopper starts with label `compiler`. News (Other) has an unsubscribe header.

## Driving it with tmux

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
"$SCRIPTS/start.sh"
"$SCRIPTS/send.sh" Enter
"$SCRIPTS/send.sh" l
"$SCRIPTS/send.sh" work
"$SCRIPTS/send.sh" Enter
"$SCRIPTS/snap.sh" labeled          # work on Ada's row
"$SCRIPTS/send.sh" j
"$SCRIPTS/send.sh" y
"$SCRIPTS/snap.sh" label-removed    # compiler gone from Grace
"$SCRIPTS/send.sh" k
"$SCRIPTS/send.sh" v
"$SCRIPTS/send.sh" other
"$SCRIPTS/send.sh" Enter
"$SCRIPTS/snap.sh" moved            # Ada gone from Important
"$SCRIPTS/send.sh" Tab
"$SCRIPTS/send.sh" j                # News
"$SCRIPTS/send.sh" C-u
"$SCRIPTS/snap.sh" unsubscribed     # News gone from Other
"$SCRIPTS/send.sh" Tab
"$SCRIPTS/send.sh" h
"$SCRIPTS/snap.sh" remind-picker
"$SCRIPTS/send.sh" j                # tomorrow
"$SCRIPTS/send.sh" Enter
"$SCRIPTS/send.sh" g
"$SCRIPTS/send.sh" h
"$SCRIPTS/snap.sh" reminded         # Grace + weekday time
```

## Gotchas

- Prompt text is typed as ordinary runes; do not send a single `work` key name if your tmux build treats it as a key. Prefer `send.sh w o r k` if a blob fails.
- `ctrl+u` in a thread is half-page-up, not unsubscribe.
- `shift+r` is `send.sh R`.
- Demo unsubscribe has no network side effect; assert the row left Other (or appears under `g m` / `g e`).
