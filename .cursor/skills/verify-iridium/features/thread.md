# Thread

## Sub-features

- Open with `Enter` on a list row; title is the subject, muted sender under it
- Each Gmail/demo message is its own block: `▸` collapsed header, `▼` expanded body
- Latest message starts expanded; older messages start collapsed
- Focus marker `>` on the current message header
- `o` cycles the focused message: expand → (if present) show quoted reply → collapse
- `shift+o` / `O` expands every message, or restores latest-only
- `n` / `p` move focus to the next / previous message (viewport follows). No-op at the ends does not jump the viewport
- HTML-only bodies render as readable text (`noon version` in the Ada demo)
- Quoted replies start hidden as `▸ quoted reply` (trailing `>` / `wrote:` / `-----Original Message-----` only)
- Attachments list as `attachment  <filename>`; `a` writes the first non-empty part on the focused message
- Save dir is `IRIDIUM_DOWNLOAD_DIR` (start.sh forwards that env into tmux) or `$TMPDIR/iridium-downloads`
- Files are `0600`, created with `O_EXCL|O_NOFOLLOW`; a second save of the same name becomes `draft-2.txt`
- Status footer clears when a thread opens and on every thread key except `a`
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
rm -rf "$IRIDIUM_DOWNLOAD_DIR"
mkdir -p "$IRIDIUM_DOWNLOAD_DIR"
"$SCRIPTS/start.sh"
"$SCRIPTS/send.sh" Enter            # sign-in → list (Ada is first)
"$SCRIPTS/send.sh" Enter            # open thread
# wait for Notes from Tuesday + noon version
"$SCRIPTS/snap.sh" thread-open
"$SCRIPTS/send.sh" a
"$SCRIPTS/snap.sh" thread-saved     # saved $IRIDIUM_DOWNLOAD_DIR/draft.txt  mode 600
"$SCRIPTS/send.sh" a
"$SCRIPTS/snap.sh" thread-saved-2   # draft-2.txt
"$SCRIPTS/send.sh" n
"$SCRIPTS/snap.sh" n-at-last        # still > ▼ Ada … Tue 11:02
"$SCRIPTS/send.sh" Escape
"$SCRIPTS/send.sh" j                # Grace
"$SCRIPTS/send.sh" Enter
"$SCRIPTS/snap.sh" next-thread      # Compiler flag; footer not "saved"
```

Stable strings: `Notes from Tuesday`, `Ada Lovelace`, `You`, `Tue 10:04`, `Tue 10:18`, `Tue 11:02`, `noon version`, `quoted reply`, `attachment  draft.txt`, `Looks good`, `saved `, `Compiler flag`.

Side effect: `$IRIDIUM_DOWNLOAD_DIR/draft.txt` then `draft-2.txt`, both mode `600`, contents `Iridium draft v2`.

## Gotchas

- Opening a thread is async (`loadThread`). Snap only after `Notes from Tuesday` and the latest body (`noon version`) appear.
- `g` is both “go chord” and “goto top” (`gg` in a thread). Prefer `Escape` then list keys if the chord state is unknown.
- `o` on an already-expanded message with a hidden quote opens the quote; one more `o` collapses the message.
- `a` saves the first attachment that has bytes or an `attachmentId` on the **focused** message. The Ada demo attaches `draft.txt` to the latest message (focused on open).
- Gmail `Get` stores `AttachmentID` only. Bytes download when `a` is pressed. A failed fetch with `Size>0` shows `attachment download failed`.
