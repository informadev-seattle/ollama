# Fedora RPM spec for the Ollama desktop app (ollama-app).
#
# NOTE: this build needs NETWORK ACCESS during the build stage (npm ci for the React UI
# and go module downloads). That is fine for a local `rpmbuild` but means the
# package cannot be built in Koji/Mock with network disabled. Vendor the npm
# and Go dependencies into the source tarball if you need an offline build.
#
# Build (from a checkout of the repo):
#   VER=0.0.0
#   git archive --format=tar.gz --prefix=ollama-$VER/ -o ~/rpmbuild/SOURCES/ollama-$VER.tar.gz HEAD
#   rpmbuild -ba --define "ollama_version $VER" app/linux/ollama-app.spec
#
# Override the version with --define "ollama_version X.Y.Z".

%global ollama_version 0.0.0

Name:           ollama-app
Version:        %{ollama_version}
Release:        1%{?dist}
Summary:        Desktop application for running large language models with Ollama
License:        MIT
URL:            https://ollama.com
Source0:        https://github.com/ollama/ollama/archive/refs/tags/v%{version}.tar.gz#/ollama-%{version}.tar.gz

ExclusiveArch:  %{golang_arches}
# The Go code uses cgo against GTK 3 and WebKitGTK 4.1.
# Shared-library requirements are auto-generated from linkage.
BuildRequires:  golang
BuildRequires:  nodejs
BuildRequires:  nodejs-npm
BuildRequires:  gcc
BuildRequires:  gcc-c++
BuildRequires:  pkgconfig(gtk+-3.0)
BuildRequires:  pkgconfig(webkit2gtk-4.1)
BuildRequires:  desktop-file-utils
BuildRequires:  libappstream-glib
BuildRequires:  hicolor-icon-theme

# Optional helpers used at runtime for file dialogs and opening links.
Recommends:     kdialog
Recommends:     xdg-utils
# The ollama CLI/server is NOT required here: the upstream install script puts
# it in /usr/local/bin. Do not add a hard Requires on an ollama package.

%description
Ollama desktop app: a graphical front end for running open large language
models locally with the ollama server. It handles ollama:// URLs and can run
in the background from the system tray.

The ollama command-line tool and server must be installed separately.

%prep
%autosetup -n ollama-%{version}

%build
# Frontend first: the Go binary embeds app/ui/app/dist.
cd app/ui/app
npm ci --no-audit --no-fund
npm run build
cd -

# Go build. GOCACHE/GOMODCACHE are kept inside the build tree.
export GOCACHE=%{_builddir}/.gocache
export GOMODCACHE=%{_builddir}/.gomodcache
export CGO_ENABLED=1
export CGO_CFLAGS="%{optflags}"
export CGO_LDFLAGS="%{?__global_ldflags}"
go build -trimpath -buildmode=pie \
    -ldflags "-X=github.com/ollama/ollama/version.Version=%{version}" \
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
appstream-util validate-relax --nonet \
    %{buildroot}%{_metainfodir}/com.ollama.ollama.metainfo.xml

%files
%license LICENSE
%{_bindir}/ollama-app
%{_datadir}/applications/com.ollama.ollama.desktop
%{_metainfodir}/com.ollama.ollama.metainfo.xml
%dir %{_datadir}/icons/hicolor/16x16
%dir %{_datadir}/icons/hicolor/16x16/apps
%{_datadir}/icons/hicolor/16x16/apps/ollama.png
%dir %{_datadir}/icons/hicolor/22x22
%dir %{_datadir}/icons/hicolor/22x22/apps
%{_datadir}/icons/hicolor/22x22/apps/ollama.png
%dir %{_datadir}/icons/hicolor/24x24
%dir %{_datadir}/icons/hicolor/24x24/apps
%{_datadir}/icons/hicolor/24x24/apps/ollama.png
%dir %{_datadir}/icons/hicolor/32x32
%dir %{_datadir}/icons/hicolor/32x32/apps
%{_datadir}/icons/hicolor/32x32/apps/ollama.png
%dir %{_datadir}/icons/hicolor/48x48
%dir %{_datadir}/icons/hicolor/48x48/apps
%{_datadir}/icons/hicolor/48x48/apps/ollama.png
%dir %{_datadir}/icons/hicolor/64x64
%dir %{_datadir}/icons/hicolor/64x64/apps
%{_datadir}/icons/hicolor/64x64/apps/ollama.png
%dir %{_datadir}/icons/hicolor/128x128
%dir %{_datadir}/icons/hicolor/128x128/apps
%{_datadir}/icons/hicolor/128x128/apps/ollama.png
%dir %{_datadir}/icons/hicolor/256x256
%dir %{_datadir}/icons/hicolor/256x256/apps
%{_datadir}/icons/hicolor/256x256/apps/ollama.png
