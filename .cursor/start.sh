#!/usr/bin/env bash
# Boot the mail API. OAuth stays off unless Google secrets are present.
set -euo pipefail

export PATH="/usr/local/go/bin:/usr/local/bin:${PATH}"
export MAIL_ADDR="${MAIL_ADDR:-:8081}"
export MAIL_DB="${MAIL_DB:-/tmp/iridium-mail.db}"

if curl -fsS --max-time 1 http://127.0.0.1:8081/healthz >/dev/null 2>&1; then
  exit 0
fi

if [[ ! -x /usr/local/bin/iridium-server ]]; then
  echo "iridium-server missing; run .cursor/install.sh" >&2
  exit 1
fi

exec /usr/local/bin/iridium-server
