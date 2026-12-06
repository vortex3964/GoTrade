#!/usr/bin/env bash
# Fast-forward the GoTrade checkout and atomically rebuild the installed binary.
# Refuses to overwrite uncommitted tracked changes or a diverged branch.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SOURCE="$ROOT"
BIN=""
GOTRADE_BIN_NAME="GoTrade"

usage() {
  cat <<'EOF'
Usage: update.sh [--source DIR] [--bin PATH]

Pulls the current branch's upstream with --ff-only, rebuilds GoTrade, and
atomically replaces the target binary. The default binary is
$HOME/.local/bin/GoTrade (or GOTRADE_BIN_DIR/GoTrade).
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --source)
      [ "$#" -ge 2 ] || { echo "--source needs a value" >&2; exit 2; }
      SOURCE="$2"; shift 2 ;;
    --bin)
      [ "$#" -ge 2 ] || { echo "--bin needs a value" >&2; exit 2; }
      BIN="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown argument: $1" >&2; usage >&2; exit 2 ;;
  esac
done

if ! command -v go >/dev/null 2>&1; then
  echo "GoTrade upgrade needs Go 1.22 or newer." >&2
  exit 1
fi
if ! command -v git >/dev/null 2>&1; then
  echo "GoTrade upgrade needs git." >&2
  exit 1
fi

SOURCE="$(cd "$SOURCE" && pwd)"
cd "$SOURCE"

if ! git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  echo "Not a Git checkout: $SOURCE" >&2
  exit 1
fi
if ! git remote get-url origin >/dev/null 2>&1; then
  echo "No origin remote configured in $SOURCE" >&2
  exit 1
fi
if [ -n "$(git status --porcelain)" ]; then
  echo "Local changes are present. Commit or stash them before upgrading:" >&2
  git status --short >&2
  exit 1
fi

if [ -z "$BIN" ]; then
  CONFIG_ROOT="${GOTRADE_CONFIG_DIR:-${XDG_CONFIG_HOME:-$HOME/.config}}"
  INSTALLED_BIN_FILE="$CONFIG_ROOT/gotrade/bin-path"
  if [ -n "${GOTRADE_BIN_DIR:-}" ]; then
    BIN="$GOTRADE_BIN_DIR/$GOTRADE_BIN_NAME"
  elif [ -f "$INSTALLED_BIN_FILE" ]; then
    BIN="$(sed -n '1p' "$INSTALLED_BIN_FILE")"
  else
    BIN="$HOME/.local/bin/$GOTRADE_BIN_NAME"
  fi
fi
if [ -z "$BIN" ]; then
  echo "Could not determine the installed GoTrade binary; pass --bin." >&2
  exit 1
fi
if [ -d "$BIN" ]; then
  echo "Target is a directory: $BIN" >&2
  exit 1
fi

echo "Fetching origin..."
git fetch --prune --quiet
UPSTREAM="$(git rev-parse --abbrev-ref --symbolic-full-name '@{u}' 2>/dev/null || true)"
if [ -z "$UPSTREAM" ]; then
  for candidate in origin/main origin/master; do
    if git rev-parse --verify --quiet "$candidate" >/dev/null; then
      UPSTREAM="$candidate"
      break
    fi
  done
fi
if [ -z "$UPSTREAM" ]; then
  echo "No upstream branch found; set one with git branch --set-upstream-to." >&2
  exit 1
fi

LOCAL="$(git rev-parse HEAD)"
REMOTE="$(git rev-parse "$UPSTREAM")"
if [ "$LOCAL" = "$REMOTE" ]; then
  echo "Already up to date ($(git rev-parse --short HEAD))."
  if [ -x "$BIN" ]; then
    exit 0
  fi
  echo "Installed binary is missing; rebuilding..."
elif git merge-base --is-ancestor "$LOCAL" "$REMOTE"; then
  echo "Updating $(git rev-parse --short "$LOCAL") -> $(git rev-parse --short "$REMOTE")..."
  git merge --ff-only --quiet "$UPSTREAM"
elif git merge-base --is-ancestor "$REMOTE" "$LOCAL"; then
  echo "Local branch is ahead of $UPSTREAM; rebuilding from the local checkout."
else
  echo "Local branch has diverged from $UPSTREAM." >&2
  echo "Merge or rebase first; refusing to discard work." >&2
  exit 1
fi

mkdir -p "$(dirname "$BIN")"
TMP="$(mktemp "${BIN}.new.XXXXXX")"
trap 'rm -f "$TMP"' EXIT
echo "Building GoTrade..."
go build -trimpath -ldflags="-s -w" -o "$TMP" ./cmd/gotrade
chmod 0755 "$TMP"
"$TMP" --version >/dev/null
mv -f "$TMP" "$BIN"
trap - EXIT

echo "Upgraded: $BIN"
"$BIN" --version
