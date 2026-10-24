#!/usr/bin/env bash
# Shared paths and helpers for verify-iridium. Source only; do not execute.
set -euo pipefail

iridium_repo_root() {
  local here
  here="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../.." && pwd)"
  if [[ -d "$here/cli/cmd/iridium" ]]; then
    printf '%s\n' "$here"
    return
  fi
  here="$(pwd)"
  while [[ "$here" != / ]]; do
    if [[ -d "$here/cli/cmd/iridium" ]]; then
      printf '%s\n' "$here"
      return
    fi
    here="$(dirname "$here")"
  done
  echo "iridium repo root not found" >&2
  return 1
}

IRIDIUM_ROOT="$(iridium_repo_root)"
IRIDIUM_EVIDENCE_DIR="${IRIDIUM_EVIDENCE_DIR:-/opt/cursor/artifacts/verify-iridium}"
# Artifacts mounts are often noexec — keep the binary on a normal filesystem.
IRIDIUM_BIN="${IRIDIUM_BIN:-/tmp/iridium-verify/bin/iridium}"
IRIDIUM_REV_FILE="${IRIDIUM_REV_FILE:-$IRIDIUM_EVIDENCE_DIR/iridium.rev}"
IRIDIUM_SESSION_FILE="${IRIDIUM_SESSION_FILE:-$IRIDIUM_EVIDENCE_DIR/session.name}"
IRIDIUM_COLS="${IRIDIUM_COLS:-100}"
IRIDIUM_ROWS="${IRIDIUM_ROWS:-32}"
IRIDIUM_READY_DEFAULT="Important"
IRIDIUM_READY_TRIES="${IRIDIUM_READY_TRIES:-100}"

export PATH="/usr/local/go/bin:/usr/local/bin:${PATH}"

iridium_evidence_dir() {
  mkdir -p "$IRIDIUM_EVIDENCE_DIR/bin" "$IRIDIUM_EVIDENCE_DIR/snaps"
  printf '%s\n' "$IRIDIUM_EVIDENCE_DIR"
}

iridium_session() {
  if [[ -n "${IRIDIUM_VERIFY_SESSION:-}" ]]; then
    printf '%s\n' "$IRIDIUM_VERIFY_SESSION"
    return
  fi
  if [[ -f "$IRIDIUM_SESSION_FILE" ]]; then
    cat "$IRIDIUM_SESSION_FILE"
    return
  fi
  echo "no verify session (run start.sh)" >&2
  return 1
}

iridium_build() {
  local root rev dest
  root="$(iridium_repo_root)"
  dest="$(iridium_evidence_dir)"
  rev="$(git -C "$root" rev-parse HEAD)"
  mkdir -p "$(dirname "$IRIDIUM_BIN")"
  (cd "$root/cli" && go build -o "$IRIDIUM_BIN" ./cmd/iridium)
  chmod +x "$IRIDIUM_BIN"
  printf '%s\n' "$rev" >"$IRIDIUM_REV_FILE"
  printf '%s\n' "$rev" >"$dest/iridium.rev"
  printf '%s\n' "$IRIDIUM_BIN"
}

iridium_wait_for() {
  local needle="${1:?needle}"
  local tries="${2:-$IRIDIUM_READY_TRIES}"
  local session pane
  session="$(iridium_session)"
  while ((tries-- > 0)); do
    pane="$(tmux capture-pane -t "$session" -p 2>/dev/null || true)"
    if [[ "$pane" == *"$needle"* ]]; then
      return 0
    fi
    sleep 0.15
  done
  echo "ready string not found: $needle" >&2
  tmux capture-pane -t "$session" -p >&2 || true
  return 1
}

iridium_wait_ready() {
  local tries="${1:-$IRIDIUM_READY_TRIES}"
  local session pane
  session="$(iridium_session)"
  while ((tries-- > 0)); do
    pane="$(tmux capture-pane -t "$session" -p 2>/dev/null || true)"
    if [[ "$pane" == *"Important"* || "$pane" == *"Loading list"* ]]; then
      return 0
    fi
    sleep 0.15
  done
  echo "ready string not found: Important or Loading list" >&2
  tmux capture-pane -t "$session" -p >&2 || true
  return 1
}
