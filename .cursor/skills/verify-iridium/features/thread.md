# Thread

## Sub-features

- Open with `Enter` on a list row; title is the subject, muted sender under it
- Body is a viewport (`j`/`k`, `ctrl+d`/`ctrl+u`, `ctrl+f`/`ctrl+b`, `g`/`G`, space)
- Footer: `j/k  enter reply-all  e done  esc`
- `Enter` in the thread is reply-all (compose); `r` reply; `f` forward; `e` done and return to list
- `Escape` returns to the list

## How to get to it (user POV)

Inbox → highlight a row → Enter.

## Driving it with tmux

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
"$SCRIPTS/start.sh"
"$SCRIPTS/send.sh" Enter            # sign-in → list (Ada is first)
"$SCRIPTS/send.sh" Enter            # open thread
"$SCRIPTS/snap.sh" thread           # Notes from Tuesday, From  Ada Lovelace
"$SCRIPTS/send.sh" Escape
"$SCRIPTS/snap.sh" back-to-list
```

## Gotchas

- Opening a thread is async (`loadThread`). Snap only after `Notes from Tuesday` (or the subject you opened) appears.
- `o` / `n` / `p` are bound as scroll, not as Superhuman-style expand / next-message. The body is one concatenated string.
- `g` is both “go chord” and “goto top” (`gg` in a thread). Prefer `Escape` then list keys if the chord state is unknown.
