#!/usr/bin/env bash
# Idempotent Cloud Agent install for Iridium (Go 1.26+ toolchain + module caches).
set -euo pipefail

export PATH="/usr/local/go/bin:/usr/local/bin:${PATH}"
GO_VERSION="${IRIDIUM_GO_VERSION:-1.26.10}"

go_ok() {
  command -v go >/dev/null 2>&1 || return 1
  local ver
  ver="$(go version 2>/dev/null || true)"
  [[ "$ver" =~ go1\.(2[6-9]|[3-9][0-9]) ]]
}

if ! go_ok; then
  arch="$(uname -m)"
  case "$arch" in
    x86_64) goarch=amd64 ;;
    aarch64|arm64) goarch=arm64 ;;
    *) echo "unsupported arch: $arch" >&2; exit 1 ;;
  esac
  tarball="go${GO_VERSION}.linux-${goarch}.tar.gz"
  tmp="$(mktemp)"
  curl -fsSL "https://go.dev/dl/${tarball}" -o "$tmp"
  sudo rm -rf /usr/local/go
  sudo tar -C /usr/local -xzf "$tmp"
  rm -f "$tmp"
fi

if [[ -x /usr/local/go/bin/go ]]; then
  sudo ln -sfn /usr/local/go/bin/go /usr/local/bin/go
  sudo ln -sfn /usr/local/go/bin/gofmt /usr/local/bin/gofmt
fi

if ! command -v tmux >/dev/null 2>&1 || ! command -v aha >/dev/null 2>&1; then
  sudo apt-get update -qq
  sudo DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends tmux aha
fi

export GOPATH="${GOPATH:-$HOME/go}"
export GOCACHE="${GOCACHE:-$HOME/.cache/go-build}"
export GOPROXY="${GOPROXY:-https://proxy.golang.org,direct}"
mkdir -p "$GOPATH" "$GOCACHE"

(cd backend && go mod download && go build -o /tmp/iridium-server ./cmd/server)
(cd cli && go mod download && go build -o /tmp/iridium ./cmd/iridium)
sudo install -m 0755 /tmp/iridium-server /usr/local/bin/iridium-server
sudo install -m 0755 /tmp/iridium /usr/local/bin/iridium

go version
tmux -V
command -v aha
