#!/usr/bin/env bash
#
# Builds the release tarball from an already-built binary:
#
#   app/linux/make-tarball.sh <version> <path-to-ollama-app> <output-dir>
#
# Produces <output-dir>/ollama-app-<version>-linux-x86_64.tar.gz containing
# ollama-app, install.sh, the desktop file, icons, LICENSE and a short README.

set -euo pipefail

[[ $# -eq 3 ]] || { echo "usage: $0 <version> <binary> <output-dir>" >&2; exit 2; }
VERSION="$1"; BIN="$2"; OUT="$3"

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/../.." && pwd)"
NAME="ollama-app-${VERSION}-linux-x86_64"

[[ -x "$BIN" ]] || { echo "error: binary not found or not executable: $BIN" >&2; exit 1; }

STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT
D="$STAGE/$NAME"
mkdir -p "$D" "$OUT"

install -m 0755 "$BIN" "$D/ollama-app"
install -m 0755 "$SCRIPT_DIR/install.sh" "$D/install.sh"
install -m 0644 "$SCRIPT_DIR/com.ollama.ollama.desktop" "$D/com.ollama.ollama.desktop"
cp -r "$SCRIPT_DIR/icons" "$D/icons"
install -m 0644 "$REPO_ROOT/LICENSE" "$D/LICENSE"
install -m 0644 "$SCRIPT_DIR/tarball-README.txt" "$D/README.txt"

tar --sort=name --owner=0 --group=0 --numeric-owner -C "$STAGE" \
    -czf "$OUT/$NAME.tar.gz" "$NAME"
echo "wrote $OUT/$NAME.tar.gz"
