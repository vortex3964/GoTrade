#!/usr/bin/env bash
# GoTrade launcher for Linux/macOS: build only when needed, then run.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT"

if ! command -v go >/dev/null 2>&1; then
  echo "GoTrade needs Go 1.22 or newer." >&2
  echo "Install Go from https://go.dev/dl/, then run: ./run.sh" >&2
  exit 1
fi

OUT_DIR="$ROOT/.gotrade"
BIN="$OUT_DIR/GoTrade"
mkdir -p "$OUT_DIR"

NEED_BUILD=0
if [ ! -x "$BIN" ]; then
  NEED_BUILD=1
elif [ go.mod -nt "$BIN" ] || [ go.sum -nt "$BIN" ]; then
  NEED_BUILD=1
elif find cmd internal -type f -newer "$BIN" -print -quit | grep -q .; then
  NEED_BUILD=1
fi

if [ "$NEED_BUILD" -eq 1 ]; then
  echo "Building GoTrade…" >&2
  go build -trimpath -o "$BIN" ./cmd/gotrade
fi

exec "$BIN" "$@"
