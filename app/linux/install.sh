#!/usr/bin/env bash
#
# Per-user installer for the Ollama desktop app. Does not need root.
#
#   ./app/linux/install.sh             install dist/ollama-app for the current user
#   ./app/linux/install.sh --uninstall remove what this script installed
#
# The same script is shipped in the release tarball (ollama-app next to it):
#   ./install.sh                       install ./ollama-app
#   ./install.sh --uninstall
#
# Installs into:
#   ~/.local/bin/ollama-app
#   ~/.local/share/applications/com.ollama.ollama.desktop
#   ~/.local/share/icons/hicolor/<size>/apps/ollama.png
#
# The binary is taken from $OLLAMA_APP_BIN if set, otherwise from ./ollama-app
# next to this script (release tarball layout), otherwise from
# <repo>/dist/ollama-app (see build.sh).
# The desktop file and icons are read from next to this script in both layouts.

set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/../.." 2>/dev/null && pwd || echo "$SCRIPT_DIR")"

APP_ID="com.ollama.ollama"
DESKTOP_FILE="$APP_ID.desktop"
BIN_NAME="ollama-app"
MIME_TYPE="x-scheme-handler/ollama"

if [[ -n "${OLLAMA_APP_BIN:-}" ]]; then
    SRC_BIN="$OLLAMA_APP_BIN"
elif [[ -f "$SCRIPT_DIR/$BIN_NAME" ]]; then
    SRC_BIN="$SCRIPT_DIR/$BIN_NAME"      # unpacked release tarball
else
    SRC_BIN="$REPO_ROOT/dist/$BIN_NAME"  # repository checkout
fi
SRC_DESKTOP="$SCRIPT_DIR/$DESKTOP_FILE"
SRC_ICON_ROOT="$SCRIPT_DIR/icons/hicolor"

DATA_HOME="${XDG_DATA_HOME:-$HOME/.local/share}"
CONFIG_HOME="${XDG_CONFIG_HOME:-$HOME/.config}"
BIN_DIR="$HOME/.local/bin"
APP_DIR="$DATA_HOME/applications"
ICON_ROOT="$DATA_HOME/icons/hicolor"
MIMEAPPS="$CONFIG_HOME/mimeapps.list"

log()  { printf '%s\n' "$*"; }
warn() { printf 'warning: %s\n' "$*" >&2; }
die()  { printf 'error: %s\n' "$*" >&2; exit 1; }

usage() {
    cat <<EOF
Usage: $(basename -- "$0") [--uninstall]

  (no option)   Install ollama-app for the current user (no root needed).
  --uninstall   Remove the files installed by this script.
  -h, --help    Show this help.

Environment:
  OLLAMA_APP_BIN  Path to the binary (default: ./$BIN_NAME next to this script,
                  else $REPO_ROOT/dist/$BIN_NAME)
EOF
}

refresh_caches() {
    if command -v update-desktop-database >/dev/null 2>&1; then
        update-desktop-database -q "$APP_DIR" || warn "update-desktop-database failed"
    fi
    if command -v gtk-update-icon-cache >/dev/null 2>&1 && [[ -d "$ICON_ROOT" ]]; then
        gtk-update-icon-cache -q -t -f "$ICON_ROOT" || warn "gtk-update-icon-cache failed"
    fi
    if command -v kbuildsycoca6 >/dev/null 2>&1; then
        kbuildsycoca6 --noincremental >/dev/null 2>&1 || true
    fi
}

install_app() {
    [[ -f "$SRC_BIN" ]] || die "binary not found: $SRC_BIN (run build.sh first, or set OLLAMA_APP_BIN)"
    [[ -x "$SRC_BIN" ]] || die "binary is not executable: $SRC_BIN"
    [[ -f "$SRC_DESKTOP" ]] || die "desktop file not found: $SRC_DESKTOP"
    [[ -d "$SRC_ICON_ROOT" ]] || die "icon directory not found: $SRC_ICON_ROOT"

    mkdir -p "$BIN_DIR" "$APP_DIR"
    install -m 0755 "$SRC_BIN" "$BIN_DIR/$BIN_NAME"
    install -m 0644 "$SRC_DESKTOP" "$APP_DIR/$DESKTOP_FILE"
    log "installed $BIN_DIR/$BIN_NAME"
    log "installed $APP_DIR/$DESKTOP_FILE"

    # Copy every icon size present in the source tree.
    local icon rel
    while IFS= read -r -d '' icon; do
        rel="${icon#"$SRC_ICON_ROOT"/}"
        mkdir -p "$ICON_ROOT/$(dirname -- "$rel")"
        install -m 0644 "$icon" "$ICON_ROOT/$rel"
    done < <(find "$SRC_ICON_ROOT" -type f -name 'ollama.png' -print0)
    log "installed icons under $ICON_ROOT"

    if command -v xdg-mime >/dev/null 2>&1; then
        xdg-mime default "$DESKTOP_FILE" "$MIME_TYPE" \
            || warn "xdg-mime could not register the ollama:// handler"
        log "registered $MIME_TYPE -> $DESKTOP_FILE"
    else
        warn "xdg-mime not found; ollama:// links will not be routed to the app"
    fi

    refresh_caches

    case ":$PATH:" in
        *":$BIN_DIR:"*) ;;
        *) warn "$BIN_DIR is not on your PATH" ;;
    esac
    log "done. Run: $BIN_NAME"
}

prune_caches() {
    # Drop the regenerated caches when nothing else is left in their directory.
    if [[ -f "$APP_DIR/mimeinfo.cache" ]] && ! find "$APP_DIR" -name '*.desktop' -print -quit | grep -q .; then
        rm -f "$APP_DIR/mimeinfo.cache"
    fi
    if [[ -f "$ICON_ROOT/icon-theme.cache" ]] && ! find "$ICON_ROOT" -name '*.png' -print -quit | grep -q .; then
        rm -f "$ICON_ROOT/icon-theme.cache"
        find "$ICON_ROOT" -mindepth 1 -type d -empty -delete
    fi
}

uninstall_app() {
    local removed=0 icon rel

    if [[ -e "$BIN_DIR/$BIN_NAME" ]]; then
        rm -f "$BIN_DIR/$BIN_NAME"; log "removed $BIN_DIR/$BIN_NAME"; removed=1
    fi
    if [[ -e "$APP_DIR/$DESKTOP_FILE" ]]; then
        rm -f "$APP_DIR/$DESKTOP_FILE"; log "removed $APP_DIR/$DESKTOP_FILE"; removed=1
    fi

    # Remove only the icon files this script installs (listed from the source tree).
    if [[ -d "$SRC_ICON_ROOT" ]]; then
        while IFS= read -r -d '' icon; do
            rel="${icon#"$SRC_ICON_ROOT"/}"
            if [[ -e "$ICON_ROOT/$rel" ]]; then
                rm -f "$ICON_ROOT/$rel"; removed=1
                # Drop the size directory if we left it empty.
                rmdir --ignore-fail-on-non-empty -p "$(dirname -- "$ICON_ROOT/$rel")" 2>/dev/null || true
            fi
        done < <(find "$SRC_ICON_ROOT" -type f -name 'ollama.png' -print0)
    fi
    [[ $removed -eq 1 ]] && log "removed icons from $ICON_ROOT"


    # Undo our ollama:// default only if it points at this app.
    if [[ -f "$MIMEAPPS" ]] && grep -qxF "$MIME_TYPE=$DESKTOP_FILE" "$MIMEAPPS"; then
        sed -i "\#^$MIME_TYPE=$DESKTOP_FILE\$#d" "$MIMEAPPS"
        log "removed $MIME_TYPE default from $MIMEAPPS"
    fi

    refresh_caches
    prune_caches

    if [[ $removed -eq 0 ]]; then
        log "nothing to remove; ollama-app does not appear to be installed for this user"
    else
        log "uninstalled ollama-app"
    fi
}

main() {
    local mode=install
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --uninstall) mode=uninstall ;;
            -h|--help) usage; exit 0 ;;
            *) usage >&2; die "unknown option: $1" ;;
        esac
        shift
    done

    if [[ "$mode" == uninstall ]]; then
        uninstall_app
    else
        install_app
    fi
}

main "$@"
