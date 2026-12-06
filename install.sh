#!/usr/bin/env bash
# GoTrade installer for Linux/macOS.
# Builds a release binary named GoTrade, installs it on PATH, and records the
# source checkout for `GoTrade upgrade`.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT"

if ! command -v go >/dev/null 2>&1; then
  echo "GoTrade needs Go 1.22 or newer." >&2
  echo "Install Go from https://go.dev/dl/, then run: ./install.sh" >&2
  exit 1
fi

if [ -n "${GOTRADE_BIN_DIR:-}" ]; then
  BIN_DIR="$GOTRADE_BIN_DIR"
else
  BIN_DIR=""
  for candidate in "$HOME/.local/bin" "$HOME/bin"; do
    case ":$PATH:" in
      *":$candidate:"*)
        BIN_DIR="$candidate"
        break
        ;;
    esac
  done
  BIN_DIR="${BIN_DIR:-$HOME/.local/bin}"
fi
CONFIG_ROOT="${GOTRADE_CONFIG_DIR:-${XDG_CONFIG_HOME:-$HOME/.config}}"
CONFIG_DIR="$CONFIG_ROOT/gotrade"
BIN="$BIN_DIR/GoTrade"

mkdir -p "$BIN_DIR" "$CONFIG_DIR"

echo "Building GoTrade…"
TMP="$BIN.build.$$"
trap 'rm -f "$TMP"' EXIT
go build -trimpath -ldflags="-s -w" -o "$TMP" ./cmd/gotrade
chmod 0755 "$TMP"
"$TMP" --version >/dev/null
mv -f "$TMP" "$BIN"
trap - EXIT

json_escape() {
  printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'
}
cat > "$CONFIG_DIR/install.json" <<EOF
{
  "source_dir": "$(json_escape "$ROOT")",
  "bin_path": "$(json_escape "$BIN")"
}
EOF
chmod 0600 "$CONFIG_DIR/install.json"
printf '%s\n' "$BIN" > "$CONFIG_DIR/bin-path"
chmod 0600 "$CONFIG_DIR/bin-path"

# Copy secrets only when the installed app needs them and no config exists.
# The script never prints or inspects the file contents.
if [ -f "$ROOT/.env" ] && [ ! -f "$CONFIG_DIR/.env" ]; then
  cp "$ROOT/.env" "$CONFIG_DIR/.env"
  chmod 0600 "$CONFIG_DIR/.env"
  echo "Copied .env to $CONFIG_DIR/.env (mode 600)."
elif [ ! -f "$CONFIG_DIR/.env" ]; then
  echo
  echo "No .env found yet. Create $CONFIG_DIR/.env with:"
  echo "  FINNHUB_API_KEY=your_free_key"
fi

echo
echo "Installed: $BIN"
case ":$PATH:" in
  *":$BIN_DIR:"*)
    echo "Run: GoTrade"
    ;;
  *)
    echo "Run now: $BIN"
    echo "To use the single command \`GoTrade\`, add this to your shell profile:"
    echo "  export PATH=\"$BIN_DIR:\$PATH\""
    echo "Then open a new terminal and run: GoTrade"
    ;;
esac
echo
echo "Verify the key: GoTrade --check"
echo "Upgrade later:  GoTrade upgrade"
