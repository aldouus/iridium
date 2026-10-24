#!/usr/bin/env bash
# Kill only the verify session named in the evidence dir. Evidence is left alone.
set -euo pipefail
# shellcheck source=lib.sh
source "$(cd "$(dirname "$0")" && pwd)/lib.sh"

if [[ ! -f "$IRIDIUM_SESSION_FILE" ]]; then
  echo "no session file; nothing to stop"
  exit 0
fi

session="$(cat "$IRIDIUM_SESSION_FILE")"
if tmux has-session -t "$session" 2>/dev/null; then
  tmux kill-session -t "$session"
  echo "killed $session"
else
  echo "session already gone: $session"
fi
# Keep the name on disk so the evidence trail still records which session ran.
echo "evidence=$(iridium_evidence_dir)"
