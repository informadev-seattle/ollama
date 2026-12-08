# Ollama desktop app for Linux

> **Unofficial community build.** This Linux port of the Ollama desktop app is
> not affiliated with, endorsed by, or supported by Ollama. Please do not
> report problems with it to the Ollama project; use the issue tracker of this
> repository: https://github.com/informadev-seattle/ollama/issues

Desktop integration and packaging for the Ollama desktop app on Linux
(Fedora with KDE Plasma is the target). The Ollama server and `ollama` CLI are
installed separately, for example with the upstream install script into
`/usr/local/bin`.

## Install a released build

Prebuilt packages (x86_64 only) are on the
[Releases page](https://github.com/informadev-seattle/ollama/releases) of this
repository; releases are tagged `linux-app-vX.Y.Z`.

1. Install Ollama itself first (the server and CLI are not part of this app):
   ```sh
   curl -fsSL https://ollama.com/install.sh | sh
   ```
2. Either install the RPM (Fedora and other RPM distributions; pulls in GTK 3
   and WebKitGTK 4.1 automatically):
   ```sh
   sudo dnf install ./ollama-app-*.x86_64.rpm
   ```
   or use the tarball for a per-user install without root (the GTK 3 and
   WebKitGTK 4.1 runtime libraries must already be present):
   ```sh
   tar xzf ollama-app-X.Y.Z-linux-x86_64.tar.gz
   cd ollama-app-X.Y.Z-linux-x86_64
   ./install.sh
   ```
   The tarball installs into `~/.local`; make sure `~/.local/bin` is on your
   `PATH`.
3. Start "Ollama" from the application menu, or run `ollama-app`.

`SHA256SUMS` on the release page lets you verify the downloads
(`sha256sum -c SHA256SUMS`). The packages are not signed.

### Uninstall

```sh
sudo dnf remove ollama-app      # RPM install
./install.sh --uninstall        # tarball install (from the unpacked directory)
```

Neither removes your data (see below).

### Where things live

| What | Path |
| --- | --- |
| App and server logs (`app.log`, `server.log`) | `~/.local/state/ollama/` (`$XDG_STATE_HOME/ollama`) |
| App database (`db.sqlite`) | `~/.local/share/ollama/` (`$XDG_DATA_HOME/ollama`) |
| Autostart entry, created on first start | `~/.config/autostart/ollama-app.desktop` |
| Downloaded models (default, used by the Ollama server) | `~/.ollama/models` |

To stop starting at login, delete the autostart file. To remove everything the
app stored, delete the state and data directories above.

## Cutting a release (for the repository owner)

One-time setup: GitHub Actions is disabled on forks until you enable it. Open
the repository's **Actions** tab and click the button to enable workflows. The
upstream workflows in `.github/workflows` are not triggered by the tag below;
only `linux-app-release.yaml` is.

Push a tag named `linux-app-v` plus the version (digits and dots only, no `v`
before the number), for example 0.1.0, from the commit you want to release:

```sh
git tag -a linux-app-v0.1.0 -m "Ollama app for Linux 0.1.0 (unofficial)"
git push origin linux-app-v0.1.0
```

The workflow (`.github/workflows/linux-app-release.yaml`) runs in a Fedora
container and:

- builds the UI and binary, embedding the version, and produces an RPM and a
  source RPM with `rpmbuild` from `ollama-app.spec`;
- runs `rpmlint` (informational only), installs the RPM, and smoke-tests it
  (files, `desktop-file-validate`, `ldd`, requirements, embedded version);
- builds `ollama-app-<version>-linux-x86_64.tar.gz` with `make-tarball.sh` and
  tests its `install.sh` and `--uninstall`;
- writes `SHA256SUMS` and uploads everything as a workflow artifact;
- on a tag, creates (or updates) a GitHub Release named after the tag with the
  RPM, SRPM, tarball and `SHA256SUMS` attached.

To test without releasing, use **Actions -> linux-app-release -> Run workflow**
and enter a version: this only uploads workflow artifacts. To redo a release,
delete the release and the tag (`git push origin :refs/tags/linux-app-v0.1.0`),
then tag again; re-running the workflow on the same tag also replaces the
attached files.

Only x86_64 is built. The container image is pinned in the workflow
(`fedora:44`); bump it when that release nears end of life.

## Build dependencies (Fedora)

```sh
sudo dnf install gcc-c++ pkgconf-pkg-config gtk3-devel webkit2gtk4.1-devel golang nodejs-npm desktop-file-utils appstream rpm-build kdialog xdg-utils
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
mkdir -p ~/rpmbuild/SOURCES
git archive --format=tar.gz --prefix=ollama-$VER/ \
    -o ~/rpmbuild/SOURCES/ollama-$VER.tar.gz HEAD
rpmbuild -ba --define "ollama_version $VER" app/linux/ollama-app.spec
sudo dnf install ~/rpmbuild/RPMS/x86_64/ollama-app-$VER-1.*.rpm
```

The version must be digits and dots only. The spec sets `GOTOOLCHAIN=auto`
itself, so an older distro Go is fine as long as the Go toolchain can be
downloaded. The package installs `/usr/bin/ollama-app`, the desktop entry, AppStream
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
- `make-tarball.sh`, `tarball-README.txt`: assemble the release tarball
  (used by the release workflow; `install.sh` works from the unpacked tarball)
