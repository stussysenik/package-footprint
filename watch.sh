#!/usr/bin/env bash

set -euo pipefail

BASE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INTERVAL="${1:-60}"
shift || true

exec "$BASE_DIR/view.sh" --watch --interval "$INTERVAL" "$@"
