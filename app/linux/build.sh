#!/usr/bin/env bash
#
# Builds the React UI and the ollama-app binary into <repo>/dist/.
#
#   ./app/linux/build.sh
#
# Requires the Fedora packages listed in app/linux/README.md (gtk3-devel,
# webkit2gtk4.1-devel, golang, nodejs-npm, gcc-c++). Needs network access for
# npm and Go module downloads.
#
# Environment:
#   VERSION  optional; embedded as app/version.Version (and version.Version)
#            via -ldflags

set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/../.." && pwd)"
UI_DIR="$REPO_ROOT/app/ui/app"
DIST_DIR="$REPO_ROOT/dist"
VERSION="${VERSION:-}"

die() { printf 'error: %s\n' "$*" >&2; exit 1; }

require() {
    command -v "$1" >/dev/null 2>&1 || die "'$1' not found in PATH"
}

# go.mod pins a recent Go; Fedora defaults to GOTOOLCHAIN=local, which refuses an
# older distro Go. Let Go download the pinned toolchain (needs network).
export GOTOOLCHAIN=auto

require node
require npm
require go
require pkg-config

pkg-config --exists gtk+-3.0 || die "gtk+-3.0 development files missing (dnf install gtk3-devel)"
pkg-config --exists webkit2gtk-4.1 || die "webkit2gtk-4.1 development files missing (dnf install webkit2gtk4.1-devel)"

printf '==> building UI in %s\n' "$UI_DIR"
(
    cd -- "$UI_DIR"
    npm ci
    npm run build
)

printf '==> building ollama-app\n'
mkdir -p "$DIST_DIR"
cd -- "$REPO_ROOT"

ldflags=()
if [[ -n "$VERSION" ]]; then
    ldflags=(-ldflags "-X=github.com/ollama/ollama/app/version.Version=$VERSION -X=github.com/ollama/ollama/version.Version=$VERSION")
fi

CGO_ENABLED=1 go build "${ldflags[@]}" -o "$DIST_DIR/ollama-app" ./app/cmd/app

printf '==> built %s\n' "$DIST_DIR/ollama-app"
printf 'next: %s/install.sh\n' "$SCRIPT_DIR"
