# Compose / reply

## Sub-features

- Thread `Enter` → `Reply all` with `To  <sender>, <to>`
- Thread `r` → `Reply`; `f` → `Forward` (body prefixed with `----------`)
- List `c` → `New message` (empty recipients — there is no To/Subject editor)
- Footer: `ctrl+enter send  esc`
- Demo `Send` appends a `sent-*` thread and records `store.Last`; `z` undoes in demo only
- Body is written to `$IRIDIUM_CONFIG_DIR/draft.json` while composing; a crash/SIGTERM keeps the file. Next matching compose restores it (`draft recovered` in the status)

## How to get to it (user POV)

Open a thread, press Enter (reply-all) or `r` / `f`. Or press `c` from the list.

## Driving it with tmux

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
"$SCRIPTS/start.sh"
"$SCRIPTS/send.sh" Enter            # thread
"$SCRIPTS/send.sh" Enter            # reply-all
"$SCRIPTS/snap.sh" reply-all        # Reply all, To  Ada Lovelace, you@local
"$SCRIPTS/send.sh" '?'              # typed into the body; does not open shortcuts
"$SCRIPTS/snap.sh" compose-question # body contains ?; pane has no shortcuts overlay
"$SCRIPTS/send.sh" Escape           # discard matching draft.json only
```

Sending from tmux is unreliable (`ctrl+enter` / `ctrl+shift+enter`). Prefer asserting the compose chrome, then Escape. If you must send, try `send.sh C-Enter` and look for status `sent`; do not treat a failed send-key as a product bug without a local Bubble Tea `ctrl+enter` check.

## Gotchas

- `?` in compose is inserted into the body. It does not open shortcuts. `ctrl+k` does not open the palette. `q` types a letter; it does not quit.
- Demo send has **no file side effect**. Assert on-screen `sent` or, in unit tests only, `Memory.Last`.
- New message (`c` from the list) cannot set To/Subject in the UI today.
- `start.sh` points `IRIDIUM_CONFIG_DIR` at the evidence `config/` directory so drafts stay isolated.
