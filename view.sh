#!/usr/bin/env bash

set -euo pipefail

BASE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN_DIR="$BASE_DIR/.bin"
BIN_FILE="$BIN_DIR/package-footprint"
MODE="${1:-}"

export PATH="/opt/homebrew/opt/ruby/bin:/opt/homebrew/bin:/opt/homebrew/sbin:$HOME/.local/bin:$HOME/.cargo/bin:$HOME/.bun/bin:$PATH"

if [[ "$MODE" == "summary" || "$MODE" == "full" ]]; then
  shift
  "$BASE_DIR/collect.sh" --quiet
  TARGET_FILE="$BASE_DIR/output/report.txt"
  if [[ "$MODE" == "summary" ]]; then
    TARGET_FILE="$BASE_DIR/output/summary.txt"
  fi

  if [[ -t 1 && -x /usr/bin/less ]]; then
    /usr/bin/less -SR "$TARGET_FILE"
  else
    cat "$TARGET_FILE"
  fi
  exit 0
fi

mkdir -p "$BIN_DIR"
cd "$BASE_DIR"
go build -o "$BIN_FILE" .

exec "$BIN_FILE" "$@"
