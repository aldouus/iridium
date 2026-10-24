# Sign in (Gmail)

## Sub-features

- Centered sentence `Sign in to read your mail.`
- Button `Sign in with Google` (label becomes `Opening browser…` while `authing` is true)
- `Enter` or `a` starts `doAuth`; with empty client id this swaps in `mail.Demo()` and opens the list
- Auth errors replace the button with the error string

## How to get to it (user POV)

`iridium` with no saved token and **without** `--demo`. `--demo` skips this screen and opens the inbox.

## Driving it with tmux

The default `start.sh` launches `--demo` and never shows sign-in. To exercise this screen, start the binary yourself without `--demo` and without a token:

```bash
SCRIPTS=.cursor/skills/verify-iridium/scripts
# do not use start.sh (it always passes --demo)
```

`send.sh a` is the other bound key (`cli/internal/ui/handlers.go` `handleKey` on `screenSignIn`).

## Gotchas

- `--demo` **does** skip this screen. `Run` sets `signed=true` when `cfg.Demo`.
- The `Opening browser…` label is easy to miss; demo auth is usually faster than one frame.
- Do not press `ctrl+c` here unless you intend to quit the process (that is `tea.Quit`).
