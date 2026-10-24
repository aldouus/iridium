# Search

## Sub-features

- `/` opens a search overlay; the last query stays in the box after Escape
- `Enter` queries the store (`q=` on Gmail; local match in `--demo`), not just loaded rows
- Space is a real query character; tokens are whitespace-split, `"quoted phrases"` stay together, `from:` / `subject:` match that field
- Search results are paged; `j` past the last row loads the next page of hits
- Escape closes search and restores the previous list (and its page token); a late page for the old query is dropped

## How to get to it (user POV)

From the inbox list, press `/`. Type a term. Press Enter.

## Driving it with tmux

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
"$SCRIPTS/start.sh"
"$SCRIPTS/send.sh" Enter
# wait for Ada Lovelace
"$SCRIPTS/snap.sh" inbox-before-search
"$SCRIPTS/send.sh" /
"$SCRIPTS/snap.sh" search-overlay
"$SCRIPTS/send.sh" zephyr
"$SCRIPTS/send.sh" Enter
# wait for Hidden Zephyr
"$SCRIPTS/snap.sh" search-hits
"$SCRIPTS/send.sh" Escape
"$SCRIPTS/snap.sh" inbox-restored   # Ada back; Zephyr gone
"$SCRIPTS/send.sh" /
"$SCRIPTS/snap.sh" search-reopen    # /zephyr still shown
```

Stable strings: `Hidden Zephyr`, `Needle in the mailbox`, `/zephyr`, `Ada Lovelace`.

## Gotchas

- Search is async (`loadList` with `Query`). After Enter, wait until the hit is visible.
- Demo first page is only Ada / Grace / Alan. Zephyr is not loaded until you page or search.
- Escape restores the snapshot; it does not clear the query, so `/` again still shows it.
