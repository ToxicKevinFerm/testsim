#!/usr/bin/env bash
# Builds and packages WoWSims for one system, into build/dist:
#   tools/package/package.sh <windows|macos|linux> <version> [<owner/repo for the update check>]
# The Wails CLI's package loader fails on Go 1.27, so this does what `wails build` would: the UI must be built
# (make ui), and the Windows icon and manifest, the macOS bundle and the Linux desktop entry are made here.
set -euo pipefail
OS=$1
VERSION=${2#v}
REPO=${3:-}
cd "$(dirname "$0")/../.."
OUT=build/dist
mkdir -p "$OUT"
PKG=github.com/wowsims/forever-desktop/internal/app
LDFLAGS="-s -w -X $PKG.Version=$VERSION -X $PKG.UpdateRepo=$REPO"
TAGS=with_db,desktop,production

case "$OS" in
windows)
  # The icon, the version info and a manifest with per-monitor DPI awareness, as a .syso go build links in.
  go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64 --manifest gui --icon build/windows/icon.ico \
    --product-name WoWSims --file-description WoWSims --product-version "$VERSION" --file-version "$VERSION" \
    --original-filename WoWSims.exe --out rsrc
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags "$TAGS" -ldflags "$LDFLAGS -H windowsgui" -o "$OUT/WoWSims.exe" .
  rm -f rsrc_windows_amd64.syso
  (cd "$OUT" && zip -q "WoWSims-$VERSION-windows-x64.zip" WoWSims.exe)
  ;;
macos)
  # The flags `wails build` sets on macOS 11 and newer: Wails's file dialogs use UTType.
  export CGO_CFLAGS="${CGO_CFLAGS:+$CGO_CFLAGS }-mmacosx-version-min=10.13"
  export CGO_LDFLAGS="${CGO_LDFLAGS:+$CGO_LDFLAGS }-framework UniformTypeIdentifiers -mmacosx-version-min=10.13"
  for arch in arm64 amd64; do
    CGO_ENABLED=1 GOOS=darwin GOARCH=$arch go build -tags "$TAGS" -ldflags "$LDFLAGS" -o "$OUT/WoWSims-$arch" .
  done
  APP="$OUT/WoWSims.app"
  mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
  lipo -create -output "$APP/Contents/MacOS/WoWSims" "$OUT/WoWSims-arm64" "$OUT/WoWSims-amd64"
  rm -f "$OUT/WoWSims-arm64" "$OUT/WoWSims-amd64"
  # Info.plist from the Wails template, its placeholders filled and its optional sections dropped.
  sed -e '/{{if /,/{{end}}/d' -e 's/{{.Info.ProductName}}/WoWSims/g' -e 's/{{.OutputFilename}}/WoWSims/g' \
    -e 's/com.wails.{{.Name}}/com.wowsims.desktop/g' -e "s/{{.Info.ProductVersion}}/$VERSION/g" \
    -e 's/{{.Info.Comments}}/Sims your WoW Forever characters/g' -e 's/{{.Info.Copyright}}/WoWSims/g' \
    build/darwin/Info.plist > "$APP/Contents/Info.plist"
  ICONSET="$OUT/iconfile.iconset"
  mkdir -p "$ICONSET"
  for size in 16 32 128 256 512; do
    sips -z $size $size build/appicon.png --out "$ICONSET/icon_${size}x${size}.png" >/dev/null
    sips -z $((size * 2)) $((size * 2)) build/appicon.png --out "$ICONSET/icon_${size}x${size}@2x.png" >/dev/null
  done
  iconutil -c icns "$ICONSET" -o "$APP/Contents/Resources/iconfile.icns"
  rm -rf "$ICONSET"
  # Signed and notarized when the Apple secrets are set; otherwise an unsigned app macOS asks about on first open.
  if [ -n "${APPLE_SIGNING_IDENTITY:-}" ]; then
    codesign --force --deep --options runtime --timestamp --sign "$APPLE_SIGNING_IDENTITY" "$APP"
  fi
  ditto -c -k --keepParent "$APP" "$OUT/WoWSims-$VERSION-macos.zip"
  if [ -n "${APPLE_SIGNING_IDENTITY:-}" ] && [ -n "${APPLE_ID:-}" ]; then
    xcrun notarytool submit "$OUT/WoWSims-$VERSION-macos.zip" --apple-id "$APPLE_ID" \
      --team-id "$APPLE_TEAM_ID" --password "$APPLE_APP_PASSWORD" --wait
    xcrun stapler staple "$APP"
    rm "$OUT/WoWSims-$VERSION-macos.zip"
    ditto -c -k --keepParent "$APP" "$OUT/WoWSims-$VERSION-macos.zip"
  fi
  ;;
linux)
  # webkit2_41: Ubuntu 24.04 and newer ship WebKitGTK 4.1 only.
  CGO_ENABLED=1 go build -tags "$TAGS,webkit2_41" -ldflags "$LDFLAGS" -o "$OUT/WoWSims" .
  STAGE="$OUT/WoWSims-$VERSION-linux-x64"
  mkdir -p "$STAGE"
  cp "$OUT/WoWSims" build/appicon.png "$STAGE/"
  cat > "$STAGE/wowsims.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Name=WoWSims
Comment=Sims your WoW Forever characters
Exec=WoWSims
Icon=wowsims
Categories=Game;Utility;
DESKTOP
  tar -C "$OUT" -czf "$STAGE.tar.gz" "$(basename "$STAGE")"
  ;;
*)
  echo "usage: $0 <windows|macos|linux> <version> [<owner/repo>]" >&2
  exit 2
  ;;
esac

# The addon on its own, for players who install addons by hand or through an addon manager.
(cd addon && zip -qr "../$OUT/WoWSimsLink-$VERSION.zip" WoWSimsLink)
