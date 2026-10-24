# Help and command palette

## Sub-features

- `?` opens the `shortcuts` overlay with `keys.Cheatsheet` (includes `reply all`, `ctrl+k`, `g i`)
- The cheatsheet is **paged**: `j`/`k` (and wheel) scroll so send / scroll / filter rows are reachable on a 32-row terminal
- Footer hint `j/k scroll  a–b/n` when the map is taller than the box
- `Escape` or `?` again closes help
- `ctrl+k` opens the `command` overlay (`> ` prompt, rows such as `mark done`, `compose`)
- Type to filter; `j`/`k` move; `Enter` runs the selected command

## How to get to it (user POV)

From list or thread (not compose), press `?` or `ctrl+k`. Compose does not open the palette (`handleKey` skips Command on `screenCompose`).

## Driving it with tmux

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
"$SCRIPTS/start.sh"
"$SCRIPTS/send.sh" '?'
"$SCRIPTS/snap.sh" help-top        # shortcuts + reply all
# page to the bottom so send / scroll / filter are visible
for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do
  "$SCRIPTS/send.sh" j
done
"$SCRIPTS/snap.sh" help-bottom     # scroll / quit / send
"$SCRIPTS/send.sh" Escape
"$SCRIPTS/send.sh" C-k
"$SCRIPTS/snap.sh" palette         # command + mark done
"$SCRIPTS/send.sh" Escape
```

## Gotchas

- Quote `?` for the shell: `send.sh '?'`.
- Help is a bordered overlay centered over the last screen; `capture-pane` still sees `shortcuts`.
- Do not assert every cheatsheet row on the first frame; scroll first.
- `ctrl+k` is `send.sh C-k`. Do not send a literal `k` after `ctrl`.
