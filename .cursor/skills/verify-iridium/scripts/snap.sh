#!/usr/bin/env bash
# Capture the current pane. Writes text, ANSI, and (when possible) HTML/PNG.
# Usage: snap.sh [label]
set -euo pipefail
# shellcheck source=lib.sh
source "$(cd "$(dirname "$0")" && pwd)/lib.sh"

label="${1:-pane}"
label="$(printf '%s' "$label" | tr -cs 'A-Za-z0-9._-' '-' | sed 's/^-//;s/-$//')"
dest="$(iridium_evidence_dir)"
session="$(iridium_session)"
n="$(printf '%02d' "$(find "$dest/snaps" -maxdepth 1 -name '*.txt' 2>/dev/null | wc -l)")"
base="$dest/snaps/${n}-${label}"

tmux capture-pane -t "$session" -p >"${base}.txt"
tmux capture-pane -t "$session" -p -e >"${base}.ansi"

# Prefer a monospace <pre> so Chrome does not collapse the pane into overlapping glyphs.
{
  printf '%s\n' '<!doctype html><meta charset="utf-8"><title>iridium '"$label"'</title>'
  printf '%s\n' '<style>html,body{margin:0;background:#181818;color:#c7c7c7}pre{margin:0;padding:16px;font:15px/1.35 "DejaVu Sans Mono","Liberation Mono",ui-monospace,monospace;white-space:pre}</style>'
  printf '%s' '<pre>'
  python3 -c 'import html,sys; print(html.escape(sys.stdin.read()), end="")' <"${base}.txt"
  printf '%s\n' '</pre>'
} >"${base}.html"
if command -v aha >/dev/null 2>&1; then
  aha --black --title "iridium ${label}" <"${base}.ansi" >"${base}.aha.html"
fi
chrome=""
for c in google-chrome-stable google-chrome chromium-browser chromium; do
  if command -v "$c" >/dev/null 2>&1; then
    chrome="$c"
    break
  fi
done
if [[ -n "$chrome" ]]; then
  "$chrome" --headless --disable-gpu --no-sandbox --hide-scrollbars \
    --force-device-scale-factor=1 --window-size=1280,720 \
    --screenshot="${base}.png" \
    "file://${base}.html" >/dev/null 2>&1 || true
fi

echo "$base"
ls -1 "$base".* 2>/dev/null || true
