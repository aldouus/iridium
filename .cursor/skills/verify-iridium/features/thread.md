# Thread

## Sub-features

- Open with `Enter` on a list row; title is the subject, muted sender under it
- Each Gmail/demo message is its own block: `▸` collapsed header, `▼` expanded body
- Latest message starts expanded; older messages start collapsed
- Focus marker `>` on the current message header
- `o` cycles the focused message: expand → (if present) show quoted reply → collapse
- `shift+o` / `O` expands every message, or restores latest-only
- `n` / `p` move focus to the next / previous message (viewport follows)
- HTML-only bodies render as readable text (`noon version` in the Ada demo)
- Quoted replies start hidden as `▸ quoted reply`
- Attachments list as `attachment  <filename>`; `a` writes the focused message’s first file to `IRIDIUM_DOWNLOAD_DIR` (or `$TMPDIR/iridium-downloads`)
- Viewport still scrolls with `j`/`k`, `ctrl+d`/`ctrl+u`, `ctrl+f`/`ctrl+b`, `g`/`G`, space
- Footer: `j/k  n/p  o expand  a save  enter reply-all  e done  esc`
- `Enter` in the thread is reply-all (compose); `r` reply; `f` forward; `e` done and return to list
- `Escape` returns to the list

## How to get to it (user POV)

Inbox → highlight a row → Enter. Demo Important’s first row is Ada’s multi-message thread.

## Driving it with tmux

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
export IRIDIUM_DOWNLOAD_DIR=/tmp/iridium-downloads-verify
mkdir -p "$IRIDIUM_DOWNLOAD_DIR"
"$SCRIPTS/start.sh"
"$SCRIPTS/send.sh" Enter            # sign-in → list (Ada is first)
"$SCRIPTS/send.sh" Enter            # open thread
# wait for Notes from Tuesday + noon version
"$SCRIPTS/snap.sh" thread-open      # ▸ Ada / ▸ You / ▼ Ada + noon version + attachment  draft.txt
"$SCRIPTS/send.sh" p
"$SCRIPTS/snap.sh" thread-prev      # > on You (still collapsed)
"$SCRIPTS/send.sh" o
"$SCRIPTS/snap.sh" thread-expand    # You expanded, ▸ quoted reply
"$SCRIPTS/send.sh" o
"$SCRIPTS/snap.sh" thread-quote     # quoted lines visible
"$SCRIPTS/send.sh" n
"$SCRIPTS/send.sh" a
"$SCRIPTS/snap.sh" thread-saved     # footer saved …/draft.txt
"$SCRIPTS/send.sh" Escape
"$SCRIPTS/snap.sh" back-to-list
```

Stable strings: `Notes from Tuesday`, `Ada Lovelace`, `You`, `Tue 10:04`, `Tue 10:18`, `Tue 11:02`, `noon version`, `quoted reply`, `attachment  draft.txt`, `Looks good`, `saved `.

Side effect: `$IRIDIUM_DOWNLOAD_DIR/draft.txt` contains `Iridium draft v2`.

## Gotchas

- Opening a thread is async (`loadThread`). Snap only after `Notes from Tuesday` and the latest body (`noon version`) appear.
- `g` is both “go chord” and “goto top” (`gg` in a thread). Prefer `Escape` then list keys if the chord state is unknown.
- `o` on an already-expanded message with a hidden quote opens the quote; one more `o` collapses the message.
- `a` saves the first attachment on the **focused** message. The Ada demo attaches `draft.txt` to the latest message (focused on open).
- Attachment bytes for live Gmail are filled in `Get` when the part includes `body.data` or when `attachmentId` can be fetched. Large attachment-id-only parts that fail that fetch stay listed but save as `attachment empty`.
