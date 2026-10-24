# Iridium CLI

Terminal mail client. Charmbracelet (Bubble Tea, Bubbles, Lip Gloss).

```bash
cd cli
go test ./...
export GOOGLE_CLIENT_ID=...
export GOOGLE_CLIENT_SECRET=...
go run ./cmd/iridium
```

`--demo` uses sample threads. `--theme monochrome-light` / `--theme high-contrast` or `--theme-file path.json` overrides the default monochrome palette (ported from mise). `--plain` (or a non-empty `NO_COLOR`) drops color and box drawing and keeps text marks for unread / star / selected.

Config lives in `~/.config/iridium/config.json`:

```json
{ "theme": "monochrome" }
```

Sign in is one sentence and one button. After auth, `Important` / `Other` list sender, subject, and the first line on a single row. Enter opens the thread; Enter again is reply-all; `e` marks done. `?` is the shortcut map, `ctrl+k` is Command. Theme JSON matches the mise monochrome files under `themes/`.
