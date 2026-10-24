# Default / plain / high-contrast

The default theme uses the terminal's own colors: no painted page background, no truecolor or 256-color SGR (`38;2` / `48;2` / `38;5` / `48;5`). Hue is ANSI 0–15 (accent is bright yellow / index 11); emphasis is bold, reverse, and faint. Switching the terminal palette changes the app with no config change.

Accessible list and thread rendering. Text prefixes for unread (`N`), star (`*`), selection (`x`), and the cursor (`>`). `--plain` drops color and box drawing; `--theme high-contrast` is yellow/white on black.

## How to get to it (user POV)

```bash
go run ./cmd/iridium --demo --plain
go run ./cmd/iridium --demo --theme high-contrast
```

`NO_COLOR` (non-empty) also selects the uncolored styles.

Default (color on, follows the terminal):

```bash
env -u NO_COLOR TERM=xterm-256color COLORTERM=truecolor go run ./cmd/iridium --demo
```

Assert captured `.ansi` panes have no `38;2` / `48;2` / `38;5` / `48;5`.

## Driving it with tmux

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
IRIDIUM_ARGS='--plain' "$SCRIPTS/start.sh"
"$SCRIPTS/send.sh" Enter
"$SCRIPTS/snap.sh" plain-inbox
# expect Ada / Grace / Alan each on one line; Ada `>  N`, Grace `  *N`
"$SCRIPTS/send.sh" x
"$SCRIPTS/snap.sh" plain-selected   # Ada gutter has `x`
"$SCRIPTS/send.sh" Enter
"$SCRIPTS/snap.sh" plain-thread     # `N Notes from Tuesday`, no box drawing
"$SCRIPTS/send.sh" Enter
"$SCRIPTS/snap.sh" plain-compose    # spaces for the prompt, no color SGR
```

High-contrast (color still on):

```bash
IRIDIUM_ARGS='--theme high-contrast' "$SCRIPTS/start.sh"
```

Stable strings: `N`, `*`, `x`, `>`, `Ada Lovelace`, `Notes from Tuesday`.
