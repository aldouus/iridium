#!/usr/bin/env bash
# Build the CLI once (if needed) and start a dedicated tmux session running --demo.
set -euo pipefail
# shellcheck source=lib.sh
source "$(cd "$(dirname "$0")" && pwd)/lib.sh"

dest="$(iridium_evidence_dir)"
iridium_build >/dev/null

session="${IRIDIUM_VERIFY_SESSION:-iridium-verify-$(date +%s)-$$}"
export IRIDIUM_VERIFY_SESSION="$session"
printf '%s\n' "$session" >"$IRIDIUM_SESSION_FILE"

# Isolated session: the binary is the pane process so it owns a real TTY + alt screen.
tmux new-session -d -s "$session" -x "$IRIDIUM_COLS" -y "$IRIDIUM_ROWS" \
  "exec env IRIDIUM_DOWNLOAD_DIR=$(printf %q "${IRIDIUM_DOWNLOAD_DIR:-}") '$IRIDIUM_BIN' --demo"

iridium_wait_for "$IRIDIUM_READY_DEFAULT"
printf '%s\n' "$IRIDIUM_READY_DEFAULT" >"$dest/ready.expect"
echo "session=$session"
echo "ready=$IRIDIUM_READY_DEFAULT"
echo "evidence=$dest"
