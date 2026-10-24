# Thread

## Sub-features

- Open with `Enter` on a list row
- Subject + one-line context (`Ada Lovelace  ·  3 messages`) sit above the cards in a centered column (capped at 72)
- Every message is its own card: sender top-left (bold), short date top-right (`OCT 21`, faint), blank line, wrapped body, faint rule, footer (`To` / attachment names)
- Selected card has a blue ANSI `│` accent on its left edge; unselected cards do not
- Latest message starts selected; `j`/`k` and arrows move the selection; `n`/`p` do the same
- Selected card stays vertically centered; first card clamps to the top, last card clamps to the bottom
- `ctrl+d`/`ctrl+y` and `pgup`/`pgdn` (`ctrl+f`/`ctrl+b`) scroll inside a long selected card; `ctrl+u` is unsubscribe
- HTML-only bodies render as readable text (`noon version` in the Ada demo)
- Quoted replies render as part of the card body
- Footer of a card with files lists the filename; `a` writes the first non-empty part on the selected card
- Save dir is `IRIDIUM_DOWNLOAD_DIR` (start.sh forwards that env into tmux) or `$TMPDIR/iridium-downloads`
- Files are `0600`, created with `O_EXCL|O_NOFOLLOW`; a second save of the same name becomes `draft-2.txt`
- Status footer clears when a thread opens and on every thread key except `a`
- Footer: `j/k  cards    ctrl+d/y  scroll    enter  reply-all    e  done    esc`
- `Enter` on a selected card is reply-all (compose, owner dropped, quoting that message); `r` reply; `f` forward; `e` done and return to list
- `Escape` returns to the list and clears thread state so list `c` is New message
- Terminal colors only: default fg/bg, bold/faint, ANSI 4 accent. No truecolor or 256-color in the thread pane.

## How to get to it (user POV)

Inbox → highlight a row → Enter. Demo Important’s first row is Ada’s multi-message thread.

## Driving it with tmux

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
export IRIDIUM_DOWNLOAD_DIR=/tmp/iridium-downloads-verify
rm -rf "$IRIDIUM_DOWNLOAD_DIR"
mkdir -p "$IRIDIUM_DOWNLOAD_DIR"
export TERM=xterm-256color COLORTERM=truecolor
unset NO_COLOR
"$SCRIPTS/start.sh"
"$SCRIPTS/send.sh" Enter            # sign-in → list (Ada is first)
"$SCRIPTS/send.sh" Enter            # open thread (last card selected)
# wait for Notes from Tuesday + noon version
"$SCRIPTS/snap.sh" thread-last
"$SCRIPTS/send.sh" a
"$SCRIPTS/snap.sh" thread-saved     # saved $IRIDIUM_DOWNLOAD_DIR/draft.txt  mode 600
"$SCRIPTS/send.sh" k
"$SCRIPTS/send.sh" k                # first card (long)
"$SCRIPTS/snap.sh" thread-first
"$SCRIPTS/send.sh" C-d              # scroll inside the long card
"$SCRIPTS/snap.sh" thread-long-scroll
"$SCRIPTS/send.sh" j                # middle card, centered
"$SCRIPTS/snap.sh" thread-middle
"$SCRIPTS/send.sh" Escape
"$SCRIPTS/send.sh" j                # Grace
"$SCRIPTS/send.sh" Enter
"$SCRIPTS/snap.sh" next-thread      # Compiler flag; footer not "saved"
```

Stable strings: `Notes from Tuesday`, `Ada Lovelace`, `You`, `OCT 21`, `noon version`, `Looks good`, `START OF LONG NOTE`, `END OF LONG NOTE`, `draft.txt`, `Compiler flag`.

Side effect: `$IRIDIUM_DOWNLOAD_DIR/draft.txt` then `draft-2.txt` if saved twice, both mode `600`, contents `Iridium draft v2`.

## Gotchas

- Opening a thread is async (`loadThread`). Snap only after `Notes from Tuesday` and the latest body (`noon version`) appear.
- `g` is both “go chord” and “first card” (`gg` in a thread). Prefer `Escape` then list keys if the chord state is unknown.
- `a` saves the first attachment that has bytes or an `attachmentId` on the **selected** card. The Ada demo attaches `draft.txt` to the latest message (selected on open).
- Gmail `Get` stores `AttachmentID` only. Bytes download when `a` is pressed. A failed fetch with `Size>0` shows `attachment download failed`.
- Color proof: `tmux capture-pane -e` and grep the `.ansi` files for zero `38;2` / `48;2` / `38;5` / `48;5`.
