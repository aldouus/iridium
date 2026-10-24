# Sign in (demo)

## Sub-features

- Centered sentence `Sign in to read your mail.`
- Button `Sign in with Google` (label becomes `Opening browser…` while `authing` is true)
- `Enter` or `a` starts `doAuth`; with `--demo` or empty client id this swaps in `mail.Demo()` and opens the list
- Auth errors replace the button with the error string

## How to get to it (user POV)

`iridium --demo` (or `iridium` with no saved token). First paint is sign-in, even in demo mode.

## Driving it with tmux

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
"$SCRIPTS/start.sh"                 # ready: Sign in to read your mail.
"$SCRIPTS/snap.sh" sign-in
"$SCRIPTS/send.sh" Enter
# pane should grow Important / Other tabs and Ada Lovelace
"$SCRIPTS/snap.sh" after-auth
```

`send.sh a` is the other bound key (`cli/internal/ui/handlers.go` `handleKey` on `screenSignIn`).

## Gotchas

- `--demo` does **not** skip this screen. `Run` sets `signed=false` unless a Gmail token is loaded.
- The `Opening browser…` label is easy to miss; demo auth is usually faster than one frame.
- Do not press `ctrl+c` here unless you intend to quit the process (that is `tea.Quit`).
