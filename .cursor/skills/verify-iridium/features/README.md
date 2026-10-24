# Iridium TUI features

Drive these with the scripts in `../scripts/`. Stable strings are taken from `cli/internal/ui/views.go` and the demo store in `cli/internal/mail/demo.go`.

| Feature | First ready string | Primary keys |
| --- | --- | --- |
| [Sign in](sign-in.md) | `Sign in to read your mail.` | `Enter` or `a` |
| [Inbox](inbox.md) | `Important` + `Ada Lovelace` | `j` `k` `Tab` `e` `x` |
| [Default / plain / high-contrast](plain.md) | `Important` + `Ada Lovelace` | default (terminal ANSI 0–15) / `--plain` / `--theme high-contrast` |
| [Thread](thread.md) | `Notes from Tuesday` | `Enter` `Escape` `j` |
| [Help + command](help-command.md) | `shortcuts` / `command` | `?` `ctrl+k` `Escape` |
| [Compose / reply](compose.md) | `Reply all` | `Enter` (in thread) `Escape` |

`--demo` is the cloud default. Live Gmail needs `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET` and is out of scope for routine verify.
