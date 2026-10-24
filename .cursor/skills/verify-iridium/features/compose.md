# Compose / reply

## Sub-features

- Thread `Enter` → `Reply all` on the selected card: `net/mail` parse, owner dropped by addr-spec, cc minus to/owner, body quotes Body+Quote with caret on the first line
- Thread `r` on your own card → original To; `f` → `Forward` with the same To the screen shows
- List `c` and palette compose → `New message` (empty To, no ThreadID)
- Re-opening the same compose after esc restores the textarea
- Footer: `ctrl+enter send  esc`
- Demo `Send` appends a `sent-*` thread and records `store.Last`; `z` undoes in demo only

## How to get to it (user POV)

Open a thread, press Enter (reply-all) or `r` / `f`. Or press `c` from the list.

## Driving it with tmux

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
"$SCRIPTS/start.sh"
"$SCRIPTS/send.sh" Enter            # list
"$SCRIPTS/send.sh" Enter            # thread
"$SCRIPTS/send.sh" Enter            # reply-all
"$SCRIPTS/snap.sh" reply-all        # Reply all, To  Ada Lovelace <ada@local>, Cc  "Hopper, Grace" <grace@local>
"$SCRIPTS/send.sh" Escape           # discard
```

Sending from tmux is unreliable (`ctrl+enter` / `ctrl+shift+enter`). Prefer asserting the compose chrome, then Escape. If you must send, try `send.sh C-Enter` and look for status `sent`; do not treat a failed send-key as a product bug without a local Bubble Tea `ctrl+enter` check.

## Gotchas

- Compose captures most keys for the textarea; `?` and `ctrl+k` do not open overlays here.
- Demo send has **no file side effect**. Assert on-screen `sent` or, in unit tests only, `Memory.Last`.
- New message (`c` from list) cannot set To/Subject in the UI today.
