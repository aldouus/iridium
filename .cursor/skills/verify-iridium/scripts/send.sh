#!/usr/bin/env bash
# Forward arguments to tmux send-keys on the verify session.
# Examples:
#   send.sh Enter
#   send.sh a
#   send.sh '?'
#   send.sh C-k
#   send.sh Escape
#   send.sh e
set -euo pipefail
# shellcheck source=lib.sh
source "$(cd "$(dirname "$0")" && pwd)/lib.sh"

if [[ $# -lt 1 ]]; then
  echo "usage: send.sh <tmux-send-keys args...>" >&2
  exit 2
fi

session="$(iridium_session)"
tmux send-keys -t "$session" "$@"
sleep 0.12
