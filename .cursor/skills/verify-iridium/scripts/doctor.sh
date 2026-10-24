#!/usr/bin/env bash
# Read-only: binary is this commit, session is alive, expected screen is showing.
set -euo pipefail
# shellcheck source=lib.sh
source "$(cd "$(dirname "$0")" && pwd)/lib.sh"

root="$(iridium_repo_root)"
dest="$(iridium_evidence_dir)"
rev_now="$(git -C "$root" rev-parse HEAD)"
ok=1

if [[ ! -x "$IRIDIUM_BIN" ]]; then
  echo "FAIL binary missing: $IRIDIUM_BIN"
  ok=0
elif [[ ! -f "$IRIDIUM_REV_FILE" ]]; then
  echo "FAIL missing rev stamp: $IRIDIUM_REV_FILE"
  ok=0
else
  rev_bin="$(cat "$IRIDIUM_REV_FILE")"
  if [[ "$rev_bin" != "$rev_now" ]]; then
    echo "FAIL binary rev $rev_bin != HEAD $rev_now (rebuild with start.sh / lib iridium_build)"
    ok=0
  else
    echo "OK  binary $IRIDIUM_BIN @ $rev_now"
  fi
fi

if ! session="$(iridium_session)"; then
  echo "FAIL no session"
  ok=0
elif ! tmux has-session -t "$session" 2>/dev/null; then
  echo "FAIL tmux session dead: $session"
  ok=0
else
  echo "OK  tmux session $session"
fi

expect="$IRIDIUM_READY_DEFAULT"
if [[ -f "$dest/ready.expect" ]]; then
  expect="$(cat "$dest/ready.expect")"
fi
if [[ -n "${session:-}" ]] && tmux has-session -t "$session" 2>/dev/null; then
  pane="$(tmux capture-pane -t "$session" -p)"
  if [[ "$pane" == *"$expect"* ]] || [[ "$pane" == *"Ada Lovelace"* ]] || [[ "$pane" == *"Important"* ]] || [[ "$pane" == *"Loading list"* ]] || [[ "$pane" == *"Sign in to read your mail."* ]]; then
    echo "OK  screen shows expected UI (matched inbox, or sign-in when not demo)"
  else
    echo "FAIL expected screen text not found ($expect)"
    printf '%s\n' "$pane" | head -n 20
    ok=0
  fi
fi

if [[ "$ok" -ne 1 ]]; then
  exit 1
fi
echo "doctor ok"
