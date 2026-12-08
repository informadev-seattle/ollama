# Ollama desktop app for Linux

Desktop integration and packaging for the Ollama desktop app on Linux
(Fedora with KDE Plasma is the target). The Ollama server and `ollama` CLI are
installed separately, for example with the upstream install script into
`/usr/local/bin`.

## Build dependencies (Fedora)

```sh
sudo dnf install gcc-c++ pkgconf-pkg-config gtk3-devel webkit2gtk4.1-devel golang nodejs-npm desktop-file-utils libappstream-glib rpm-build kdialog xdg-utils
```

`kdialog` and `xdg-utils` are optional runtime helpers (file dialogs and
opening links). The `rpm-build` package is only needed for the RPM build.

Go must match the version in `go.mod`. If the Fedora `golang` package is older,
the Go toolchain is downloaded automatically (`GOTOOLCHAIN=auto`), which needs
network access.

## Build and install (per user, no root)

From the repository root:

```sh
./app/linux/build.sh          # builds the UI and writes dist/ollama-app
./app/linux/install.sh        # installs to ~/.local (no root)
```

`build.sh` runs `npm ci && npm run build` in `app/ui/app`, then
`go build -o dist/ollama-app ./app/cmd/app`. Set `VERSION=x.y.z` to embed a
version string.

Make sure `~/.local/bin` is on your `PATH`, then start the app with
`ollama-app`. Links such as `ollama://...` are routed to the app once
`install.sh` has registered the handler.

### Uninstall

```sh
./app/linux/install.sh --uninstall
```

This removes the binary, desktop entry, icons, and the `ollama://` handler
entry if it points at this app.

## RPM build

`ollama-app.spec` builds from a source tarball of the repository. The build
needs network access for npm and Go modules, so it works for a local
`rpmbuild` but not for Koji or Mock with networking disabled.

```sh
VER=0.0.0
git archive --format=tar.gz --prefix=ollama-$VER/ \
    -o ~/rpmbuild/SOURCES/ollama-$VER.tar.gz HEAD
rpmbuild -ba --define "ollama_version $VER" app/linux/ollama-app.spec
sudo dnf install ~/rpmbuild/RPMS/x86_64/ollama-app-$VER-1.*.rpm
```

The package installs `/usr/bin/ollama-app`, the desktop entry, AppStream
metainfo, and hicolor icons. It does not require the `ollama` package. It
recommends `kdialog` and `xdg-utils`.

To remove it: `sudo dnf remove ollama-app`.

## Files

- `com.ollama.ollama.desktop`: desktop entry (`ollama://` handler)
- `com.ollama.ollama.metainfo.xml`: AppStream metadata
- `icons/`: hicolor PNGs (16 to 256 px), plus `tray.png` and `tray_upgrade.png`
- `build.sh`: builds the UI and binary into `dist/`
- `install.sh`: per-user installer and uninstaller
- `ollama-app.spec`: Fedora RPM spec
