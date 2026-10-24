# Compose / reply

## Sub-features

- Thread `Enter` or list `shift+r` → `Reply all` with editable `To` / `Cc` / `Subject`
- Thread `r` → `Reply`; `f` → `Forward` (body prefixed with `----------`)
- List `c` → `New message` with empty `To` / `Cc` / `Subject` (header editor, `tab` cycles)
- Footer: `ctrl+enter / alt+enter / ctrl+s send  tab fields  esc` (or `need a recipient`)
- Focused To/Cc/Subject shows a block cursor after the value
- Demo `Send` appends a `sent-*` thread and records `store.Last`; `z` undoes in demo only

## How to get to it (user POV)

Open a thread, press Enter (reply-all) or `r` / `f`. Or press `c` from the list and fill To / Subject.

## Driving it with tmux

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
"$SCRIPTS/start.sh"
"$SCRIPTS/send.sh" Enter            # list
"$SCRIPTS/send.sh" c
"$SCRIPTS/snap.sh" new-message      # New message, To / Cc / Subject
"$SCRIPTS/send.sh" you@local
"$SCRIPTS/send.sh" Tab
"$SCRIPTS/send.sh" Tab
"$SCRIPTS/send.sh" Hello
"$SCRIPTS/send.sh" Tab
"$SCRIPTS/send.sh" hi from iridium
"$SCRIPTS/send.sh" C-s
"$SCRIPTS/snap.sh" sent             # status sent
"$SCRIPTS/send.sh" g
"$SCRIPTS/send.sh" t
"$SCRIPTS/snap.sh" sent-thread      # Hello / you@local
"$SCRIPTS/send.sh" Escape
"$SCRIPTS/send.sh" g
"$SCRIPTS/send.sh" i
"$SCRIPTS/send.sh" Enter            # thread
"$SCRIPTS/send.sh" Enter            # reply-all
"$SCRIPTS/snap.sh" reply-all        # Reply all, To  Ada Lovelace, you@local
"$SCRIPTS/send.sh" Escape           # discard
```

`ctrl+s` and `alt+enter` (`send.sh C-s` / `send.sh M-Enter`) are the reliable send keys from tmux. `ctrl+enter` is still bound. Empty To+Cc stays on the compose screen with `need a recipient`.

## Gotchas

- Compose captures most keys for the focused field; `?` and `ctrl+k` do not open overlays here.
- Demo send has **no file side effect**. Assert on-screen `sent` and the Sent split (`g t`).
- New message starts focused on `To`. `tab` / `shift+tab` move To → Cc → Subject → body.
- After a thread is open, list `c` still starts a blank new message (it does not reply).
