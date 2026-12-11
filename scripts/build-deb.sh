#!/usr/bin/env bash
# Packages a Linux build of OnAir Notifier as a .deb for Ubuntu and Debian.
#
#   scripts/build-deb.sh <binary> <arch> <version> <outdir>
#
#   binary   a linux build of ./cmd/onair-notifier
#   arch     amd64 or arm64 (Debian's names, which match Go's here)
#   version  e.g. 1.2.0; a "-" becomes "~" so dev builds sort before releases
#
# Output: <outdir>/onair-notifier_<version>_<arch>.deb
#
# It installs /usr/bin/onair-notifier, a menu entry and an icon. Start at
# login is the app's own (it writes ~/.config/autostart on first run), so the
# package needs no maintainer scripts. Needs dpkg-deb (any Debian or Ubuntu).
set -euo pipefail

if [[ $# -ne 4 ]]; then
	echo "usage: $0 <binary> <arch> <version> <outdir>" >&2
	exit 2
fi
bin=$1 arch=$2 version=${3//-/\~} out=$4
cd "$(dirname "$0")/.."

pkg=onair-notifier
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
chmod 0755 "$root" # mktemp makes it 0700, which would be the package's "./"

install -D -m 0755 "$bin" "$root/usr/bin/$pkg"
install -D -m 0644 internal/icon/onair.png "$root/usr/share/icons/hicolor/128x128/apps/$pkg.png"
install -d "$root/usr/share/applications" "$root/usr/share/doc/$pkg" "$root/DEBIAN"

cat >"$root/usr/share/applications/$pkg.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=OnAir Notifier
GenericName=Meeting sign helper
Comment=Lights your OnAir sign while the microphone or camera is in use
Exec=$pkg
Icon=$pkg
Terminal=false
Categories=Utility;
Keywords=onair;meeting;call;sign;
StartupNotify=false
EOF

cat >"$root/usr/share/doc/$pkg/copyright" <<EOF
OnAir Notifier
Copyright $(date +%Y) BinaryOps Software Inc. All rights reserved.
https://on-air.binaryops.net/about.html#notifier
EOF

size=$(du -sk --exclude=DEBIAN "$root" | cut -f1)
cat >"$root/DEBIAN/control" <<EOF
Package: $pkg
Version: $version
Architecture: $arch
Maintainer: BinaryOps Software Inc. <mark@binaryops.ca>
Installed-Size: $size
Section: utils
Priority: optional
Homepage: https://on-air.binaryops.net/about.html#notifier
Recommends: pipewire-bin, gnome-shell-extension-appindicator
Description: lights your OnAir sign during calls
 OnAir Notifier sits in the tray and tells your OnAir meeting sign when this
 computer's microphone or camera is in use, so calls that aren't on your
 calendar light the sign too. It only learns whether a device is in use: it
 never records, listens or watches.
 .
 Microphones are watched through PipeWire (pw-dump); cameras through
 /dev/video*. GNOME needs the AppIndicator extension to show the tray icon.
EOF

mkdir -p "$out"
deb="$out/${pkg}_${version}_${arch}.deb"
dpkg-deb --root-owner-group -Zxz --build "$root" "$deb" >/dev/null
dpkg-deb --info "$deb" | sed -n '/Package:/,/Recommends:/p'
echo "Built: $deb"
