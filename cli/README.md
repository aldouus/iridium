# Iridium CLI

Terminal mail client. Charmbracelet (Bubble Tea, Bubbles, Lip Gloss).

```bash
cd cli
go test ./...
# backend on :8081; Google credentials live there, not in the CLI
go run ./cmd/iridium
```

`--demo` uses sample threads. `--theme monochrome-light` or `--theme-file path.json` overrides the default monochrome palette (ported from mise).

Config lives in `~/.config/iridium/config.json`:

```json
{ "theme": "monochrome" }
```

Sign in goes through the backend (`IRIDIUM_BACKEND`, default `http://127.0.0.1:8081`). The CLI stores the session, not a Google refresh token. Mail is read from local SQLite and synced with a short-lived access token. After auth, `Important` / `Other` list sender, subject, and the first line on a single row. Enter opens the thread; Enter again is reply-all; `e` marks done. `?` is the shortcut map, `ctrl+k` is Command. Theme JSON matches the mise monochrome files under `themes/`.

Compose (`c`, `r`, `f`, or Enter in a thread) edits From, To, Cc, and Subject. Tab moves between those fields and the body. Reply-all leaves you off the recipient list. Sends are multipart, with `In-Reply-To` and `References` on replies. `ctrl+s` saves a Gmail draft. Paste an image path, a `data:image` URL, or press `ctrl+v` to attach whatever image is on the clipboard. Image parts render with the Kitty graphics protocol when the terminal supports it (`KITTY_WINDOW_ID`, Ghostty, WezTerm, or `IRIDIUM_KITTY=1`).
