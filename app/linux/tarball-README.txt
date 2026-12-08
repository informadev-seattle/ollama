Ollama desktop app for Linux - UNOFFICIAL community build
==========================================================

This is an unofficial community build of the Ollama desktop app for Linux.
It is not affiliated with, endorsed by, or supported by Ollama.
Source and issues: https://github.com/informadev-seattle/ollama

Prerequisite
------------
The Ollama server and the `ollama` command-line tool are NOT included.
Install them separately, e.g.:

    curl -fsSL https://ollama.com/install.sh | sh

Runtime libraries: GTK 3 and WebKitGTK 4.1 (Fedora: gtk3, webkit2gtk4.1;
Debian/Ubuntu: libgtk-3-0, libwebkit2gtk-4.1-0). Optional: kdialog (file
dialogs on KDE) and xdg-utils (opening links).

Install (per user, no root)
---------------------------
    ./install.sh

This installs to ~/.local/bin/ollama-app, ~/.local/share/applications/
and ~/.local/share/icons/hicolor/, and registers the ollama:// link handler.
Make sure ~/.local/bin is on your PATH, then start "Ollama" from your
application menu or run `ollama-app`.

Uninstall
---------
    ./install.sh --uninstall

Your data is left in place: logs in ~/.local/state/ollama, the database in
~/.local/share/ollama, and the autostart entry
~/.config/autostart/ollama-app.desktop (delete it yourself if you want).

Verify the download with:  sha256sum -c SHA256SUMS
Licence: MIT (see LICENSE).
