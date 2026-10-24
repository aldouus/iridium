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
export IRIDIUM_CONFIG_DIR="${IRIDIUM_CONFIG_DIR:-$dest/config}"
mkdir -p "$IRIDIUM_CONFIG_DIR"

tmux_env=(
  -e "IRIDIUM_CONFIG_DIR=${IRIDIUM_CONFIG_DIR}"
  -e "IRIDIUM_LOAD_DELAY=${IRIDIUM_LOAD_DELAY:-}"
  -e "IRIDIUM_FORCE_LOAD_ERR=${IRIDIUM_FORCE_LOAD_ERR:-}"
  -e "IRIDIUM_FORCE_PANIC=${IRIDIUM_FORCE_PANIC:-}"
  -e "IRIDIUM_THEME=${IRIDIUM_THEME:-}"
  -e "IRIDIUM_THEME_FILE=${IRIDIUM_THEME_FILE:-}"
  -e "NO_COLOR=${NO_COLOR:-}"
)

wrap="${IRIDIUM_VERIFY_WRAP:-0}"
if [[ "$wrap" == "1" ]]; then
  tmux new-session -d -s "$session" -x "$IRIDIUM_COLS" -y "$IRIDIUM_ROWS" \
    "${tmux_env[@]}" \
    "bash -lc '\"$IRIDIUM_BIN\" --demo; echo IRIDIUM_EXIT:\$?; stty -a; exec bash --noprofile --norc'"
else
  tmux new-session -d -s "$session" -x "$IRIDIUM_COLS" -y "$IRIDIUM_ROWS" \
    "${tmux_env[@]}" \
    "exec '$IRIDIUM_BIN' --demo"
fi

if ! iridium_wait_ready; then
  tmux kill-session -t "$session" >/dev/null 2>&1 || true
  exit 1
fi
printf '%s\n' "$IRIDIUM_READY_DEFAULT" >"$dest/ready.expect"
echo "session=$session"
echo "ready=$IRIDIUM_READY_DEFAULT"
echo "evidence=$dest"
