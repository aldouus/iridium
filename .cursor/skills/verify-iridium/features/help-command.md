# Help and command palette

## Sub-features

- `?` opens the `shortcuts` overlay with `keys.Cheatsheet` (includes `reply all`, `ctrl+k`, `g i`)
- `Escape` or `?` again closes help
- `ctrl+k` opens the `command` overlay (`> ` prompt, rows such as `mark done`, `compose`, `logout`)
- Type to filter; `j`/`k` move; `Enter` runs the selected command
- `logout` (alias `sign out`) clears the stored token and returns to sign-in

## How to get to it (user POV)

From list or thread (not compose), press `?` or `ctrl+k`. Compose does not open the palette (`handleKey` skips Command on `screenCompose`).

## Driving it with tmux

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
"$SCRIPTS/start.sh"
"$SCRIPTS/send.sh" Enter
"$SCRIPTS/send.sh" '?'
"$SCRIPTS/snap.sh" help             # shortcuts + reply all
"$SCRIPTS/send.sh" Escape
"$SCRIPTS/send.sh" C-k
"$SCRIPTS/snap.sh" palette          # command + mark done
"$SCRIPTS/send.sh" Escape
```

## Gotchas

- Quote `?` for the shell: `send.sh '?'`.
- Help is a bordered overlay centered over the last screen; `capture-pane` still sees `shortcuts`.
- The cheatsheet is taller than the overlay `MaxHeight`; some rows may be clipped. Assert on strings near the top (`command`, `search`, `reply all`).
- `ctrl+k` is `send.sh C-k`. Do not send a literal `k` after `ctrl`.
