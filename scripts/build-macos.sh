#!/usr/bin/env bash
# Builds OnAir Notifier for macOS: a universal (Apple silicon + Intel) app
# bundle, signed, in a disk image.
#
#   scripts/build-macos.sh
#
# Settings, all optional, from the environment:
#
#   VERSION          release version, e.g. 1.2.0 (default: the latest v* tag,
#                    else 0.0.0). Stamped into the app and its Info.plist.
#   SIGN_IDENTITY    codesign identity (default "-": ad-hoc, which runs on
#                    this Mac but which Gatekeeper blocks when downloaded).
#                    For release: "Developer ID Application: Name (TEAMID)".
#   NOTARY_PROFILE   a notarytool keychain profile (xcrun notarytool
#                    store-credentials). Set with a real SIGN_IDENTITY to
#                    notarize and staple the disk image.
#   BUNDLE_ID        default net.binaryops.onair-notifier
#
# The LogMonster key comes from the git-ignored logmonster.key, if present.
#
# Output: dist/OnAir Notifier.app and dist/OnAir-Notifier-<version>.dmg
set -euo pipefail

cd "$(dirname "$0")/.."
root=$(pwd)

app_name="OnAir Notifier"
exe=onair-notifier
bundle_id=${BUNDLE_ID:-net.binaryops.onair-notifier}
min_macos=12.0
identity=${SIGN_IDENTITY:--}
notary=${NOTARY_PROFILE:-}

if [[ -z ${VERSION:-} ]]; then
	VERSION=$(git describe --tags --abbrev=0 --match 'v*' 2>/dev/null || echo v0.0.0)
	VERSION=${VERSION#v}
fi
build_number=$(git rev-list --count HEAD)
commit=$(git rev-parse --short HEAD)
dirty=""
if [[ -n $(git status --porcelain --untracked-files=no) ]]; then
	dirty=" (with uncommitted changes)"
fi

key=""
if [[ -f logmonster.key ]]; then
	key=$(tr -d '[:space:]' <logmonster.key)
else
	echo "note: no logmonster.key, so this build won't send remote logs" >&2
fi

if [[ $identity == "-" && -n $notary ]]; then
	echo "NOTARY_PROFILE needs a real SIGN_IDENTITY: Apple won't notarize an ad-hoc signature" >&2
	exit 1
fi

work="$root/dist/macos"
app="$root/dist/$app_name.app"
dmg="$root/dist/OnAir-Notifier-$VERSION.dmg"
rm -rf "$work" "$app" "$dmg"
mkdir -p "$work"

echo "==> OnAir Notifier $VERSION (build $build_number, $commit$dirty)"

# ---- Build: one binary per architecture, then one universal binary ----

ldflags="-s -w"
ldflags+=" -X github.com/mvoorberg/onair-notifier/internal/api.Version=$VERSION"
ldflags+=" -X github.com/mvoorberg/onair-notifier/internal/remotelog.Key=$key"
export CGO_ENABLED=1
export CGO_CFLAGS="-mmacosx-version-min=$min_macos"
export CGO_LDFLAGS="-mmacosx-version-min=$min_macos"
for arch in arm64 amd64; do
	echo "==> go build ($arch)"
	# The linker repeats -lobjc for the two cgo packages; that warning is noise.
	GOOS=darwin GOARCH=$arch go build -trimpath -ldflags "$ldflags" \
		-o "$work/$exe-$arch" ./cmd/onair-notifier 2>&1 |
		{ grep -v -e 'ignoring duplicate libraries' -e '^# ' || true; }
	[[ -x "$work/$exe-$arch" ]] || { echo "build failed ($arch)" >&2; exit 1; }
done
lipo -create -output "$work/$exe" "$work/$exe-arm64" "$work/$exe-amd64"

# ---- App bundle ----

echo "==> $app_name.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp "$work/$exe" "$app/Contents/MacOS/$exe"

# The icon, from the 128 px tray artwork until there's a full-size one.
iconset="$work/AppIcon.iconset"
mkdir -p "$iconset"
src=internal/icon/onair.png
for size in 16 32 64 128; do
	sips -z $size $size "$src" --out "$iconset/icon_${size}x${size}.png" >/dev/null
done
cp "$iconset/icon_32x32.png" "$iconset/icon_16x16@2x.png"
cp "$iconset/icon_64x64.png" "$iconset/icon_32x32@2x.png"
cp "$iconset/icon_128x128.png" "$iconset/icon_64x64@2x.png"
rm "$iconset/icon_64x64.png"
iconutil -c icns -o "$app/Contents/Resources/AppIcon.icns" "$iconset"

# LSUIElement: a menu bar app, with no Dock icon or app menu.
cat >"$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key>     <string>en</string>
	<key>CFBundleDisplayName</key>           <string>$app_name</string>
	<key>CFBundleName</key>                  <string>$app_name</string>
	<key>CFBundleExecutable</key>            <string>$exe</string>
	<key>CFBundleIdentifier</key>            <string>$bundle_id</string>
	<key>CFBundleIconFile</key>              <string>AppIcon</string>
	<key>CFBundleInfoDictionaryVersion</key> <string>6.0</string>
	<key>CFBundlePackageType</key>           <string>APPL</string>
	<key>CFBundleShortVersionString</key>    <string>$VERSION</string>
	<key>CFBundleVersion</key>               <string>$build_number</string>
	<key>LSMinimumSystemVersion</key>        <string>$min_macos</string>
	<key>LSUIElement</key>                   <true/>
	<key>NSHighResolutionCapable</key>       <true/>
</dict>
</plist>
EOF
plutil -lint -s "$app/Contents/Info.plist"

# ---- Sign ----
#
# No entitlements: the notifier only asks Core Audio and CoreMediaIO whether a
# device is running and never opens one, so it needs no mic or camera access.

if [[ $identity == "-" ]]; then
	echo "==> sign (ad-hoc)"
	codesign --force --sign - "$app"
else
	echo "==> sign ($identity)"
	codesign --force --options runtime --timestamp --sign "$identity" "$app"
fi
codesign --verify --strict --verbose=1 "$app"

# ---- Disk image ----

echo "==> $(basename "$dmg")"
stage="$work/dmg"
mkdir -p "$stage"
cp -R "$app" "$stage/"
ln -s /Applications "$stage/Applications"
hdiutil create -quiet -volname "$app_name" -srcfolder "$stage" -format UDZO -ov "$dmg"
if [[ $identity != "-" ]]; then
	codesign --force --timestamp --sign "$identity" "$dmg"
fi

# ---- Notarize ----

if [[ -n $notary ]]; then
	echo "==> notarize (profile $notary)"
	xcrun notarytool submit "$dmg" --keychain-profile "$notary" --wait
	xcrun stapler staple "$dmg"
	spctl --assess --type open --context context:primary-signature --verbose "$dmg"
fi

rm -rf "$work"
echo
echo "Built: dist/$app_name.app"
echo "       dist/$(basename "$dmg")"
if [[ $identity == "-" ]]; then
	echo "Signed ad-hoc: fine on this Mac; downloaded elsewhere, Gatekeeper will block it."
fi
