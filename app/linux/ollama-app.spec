# RPM spec for the Ollama desktop app on Linux (unofficial community build).
#
# NOTE: this build needs NETWORK ACCESS during %build (npm ci for the React UI,
# Go module downloads, and a Go toolchain download if the distribution's Go is
# older than go.mod requires). That is fine for a local rpmbuild or GitHub
# Actions, but the package cannot be built in Koji/Mock with networking off.
#
# Build (from a checkout of the repo, VER without any leading "v"):
#   VER=0.1.0
#   mkdir -p ~/rpmbuild/SOURCES
#   git archive --format=tar.gz --prefix=ollama-$VER/ \
#       -o ~/rpmbuild/SOURCES/ollama-$VER.tar.gz HEAD
#   rpmbuild -ba --define "ollama_version $VER" app/linux/ollama-app.spec
#
# The version must be a plain RPM version (digits and dots; no "-").

%{!?ollama_version: %global ollama_version 0.0.0}

# Fallbacks so the spec also parses where Fedora's macro packages are absent.
%{!?_metainfodir: %global _metainfodir %{_datadir}/metainfo}
%{!?golang_arches: %global golang_arches x86_64 aarch64}

# The Go binary is built without distro Go macros, so skip debuginfo packages.
%global debug_package %{nil}

Name:           ollama-app
Version:        %{ollama_version}
Release:        1%{?dist}
Summary:        Unofficial community build of the Ollama desktop app
License:        MIT
URL:            https://github.com/informadev-seattle/ollama
Source0:        ollama-%{version}.tar.gz

ExclusiveArch:  %{golang_arches}

# The Go code uses cgo against GTK 3 and WebKitGTK 4.1.
# Shared-library requirements are generated automatically from linkage.
BuildRequires:  golang
BuildRequires:  nodejs-npm
BuildRequires:  gcc
BuildRequires:  gcc-c++
BuildRequires:  pkgconfig(gtk+-3.0)
BuildRequires:  pkgconfig(webkit2gtk-4.1)
BuildRequires:  desktop-file-utils
BuildRequires:  appstream
BuildRequires:  hicolor-icon-theme

Requires:       hicolor-icon-theme
# Optional helpers: file dialogs (kdialog) and opening links (xdg-open).
Recommends:     kdialog
Recommends:     xdg-utils
# The ollama server/CLI is deliberately NOT a dependency: it is installed
# separately (upstream install script, /usr/local/bin). Do not add a Requires
# on an "ollama" package.

%description
This is an UNOFFICIAL community build of the Ollama desktop app for Linux. It
is not affiliated with, endorsed by, or supported by Ollama.

The app is a graphical front end for chatting with large language models that
run locally on your computer. It handles ollama:// links and can run in the
background from the system tray.

The Ollama server and the "ollama" command-line tool are NOT included and must
be installed separately, for example with the upstream install script from
https://ollama.com/download.

%prep
%setup -q -n ollama-%{version}

%build
# Frontend first: the Go binary embeds app/ui/app/dist.
(cd app/ui/app && npm ci --no-audit --no-fund && npm run build)

# go.mod pins a recent Go. Fedora sets GOTOOLCHAIN=local, which would refuse to
# build with an older distro Go, so allow downloading the required toolchain.
export GOTOOLCHAIN=auto
# Keep Go caches inside the build tree.
export GOCACHE=%{_builddir}/.gocache
export GOMODCACHE=%{_builddir}/.gomodcache
export CGO_ENABLED=1
export CGO_CFLAGS="%{optflags}"
export CGO_LDFLAGS="%{?__global_ldflags}"
# "-B gobuildid" adds the ELF build-id note that rpm's brp checks require.
# The app reports app/version.Version; the server package uses version.Version.
go build -trimpath -buildmode=pie \
    -ldflags "-B gobuildid -X github.com/ollama/ollama/app/version.Version=%{version} -X github.com/ollama/ollama/version.Version=%{version}" \
    -o dist/ollama-app ./app/cmd/app

%install
install -Dpm 0755 dist/ollama-app %{buildroot}%{_bindir}/ollama-app

install -Dpm 0644 app/linux/com.ollama.ollama.desktop \
    %{buildroot}%{_datadir}/applications/com.ollama.ollama.desktop

install -Dpm 0644 app/linux/com.ollama.ollama.metainfo.xml \
    %{buildroot}%{_metainfodir}/com.ollama.ollama.metainfo.xml

# Icons: only the sizes that exist (no upscaled images).
for size in 16 22 24 32 48 64 128 256; do
    install -Dpm 0644 app/linux/icons/hicolor/${size}x${size}/apps/ollama.png \
        %{buildroot}%{_datadir}/icons/hicolor/${size}x${size}/apps/ollama.png
done

%check
desktop-file-validate %{buildroot}%{_datadir}/applications/com.ollama.ollama.desktop
appstreamcli validate --no-net \
    %{buildroot}%{_metainfodir}/com.ollama.ollama.metainfo.xml

%files
%license LICENSE
%{_bindir}/ollama-app
%{_datadir}/applications/com.ollama.ollama.desktop
%{_metainfodir}/com.ollama.ollama.metainfo.xml
%{_datadir}/icons/hicolor/*/apps/ollama.png

%changelog
* Tue Dec 08 2026 Community packager - %{version}-1
- Unofficial community build of the Ollama desktop app for Linux
