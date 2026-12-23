#!/usr/bin/env bash
# Makes dist/OpsLocker.app, and a .dmg with DMG=1.
#   ARCHS="arm64 amd64"   build a universal app (Mac only)
# On a Mac this needs Xcode's command line tools. On other systems it uses the
# framework's version that needs no C compiler, and leaves Touch ID out.
. "$(dirname "$0")/common.sh"
APP=dist/OpsLocker.app
ARCHS="${ARCHS:-$([ "$(uname -s)" = Darwin ] && go env GOARCH || echo arm64)}"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources" dist/tmp

built=()
helpers=()
for arch in $ARCHS; do
  out="dist/tmp/opslocker-$arch"
  if [ "$(uname -s)" = Darwin ]; then
    export MACOSX_DEPLOYMENT_TARGET=13.0 CGO_CFLAGS=-mmacosx-version-min=13.0 CGO_LDFLAGS=-mmacosx-version-min=13.0
    CGO_ENABLED=1 GOOS=darwin GOARCH="$arch" go build -trimpath -tags production -ldflags "$FLAGS" -o "$out" .
    # The Touch ID helper. macOS shows its name when it asks for a fingerprint.
    swift_arch="${arch/amd64/x86_64}"
    swiftc -O -swift-version 5 -target "$swift_arch-apple-macos13.0" -o "dist/tmp/helper-$arch" internal/touchid/helper.swift
    helpers+=("dist/tmp/helper-$arch")
  else
    CGO_ENABLED=0 GOOS=darwin GOARCH="$arch" go build -trimpath -tags "production purego" -ldflags "$FLAGS" -o "$out" .
  fi
  built+=("$out")
done
if [ "${#built[@]}" -gt 1 ]; then
  lipo -create -output "$APP/Contents/MacOS/OpsLocker" "${built[@]}"
else
  cp "${built[0]}" "$APP/Contents/MacOS/OpsLocker"
fi
chmod 755 "$APP/Contents/MacOS/OpsLocker"
if [ "${#helpers[@]}" -gt 0 ]; then
  mkdir -p "$APP/Contents/Helpers"
  lipo -create -output "$APP/Contents/Helpers/OpsLocker" "${helpers[@]}"
  chmod 755 "$APP/Contents/Helpers/OpsLocker"
fi
cp build/appicon.icns LICENSE THIRD_PARTY_NOTICES.md "$APP/Contents/Resources/"
sed "s/@VERSION@/$VERSION/g" build/Info.plist > "$APP/Contents/Info.plist"

if [ "$(uname -s)" = Darwin ]; then
  # "-" signs without an Apple account. Set SIGN_ID to a Developer ID to
  # avoid the warning on other people's Macs.
  codesign --force --options runtime --identifier io.github.sultanhaseeb.opslocker.touchid --sign "${SIGN_ID:--}" "$APP/Contents/Helpers/OpsLocker"
  codesign --force --options runtime --sign "${SIGN_ID:--}" "$APP"
  if [ -n "${DMG:-}" ]; then
    mkdir -p dist/tmp/dmg
    cp -R "$APP" dist/tmp/dmg/
    ln -sfn /Applications dist/tmp/dmg/Applications
    hdiutil create -volname OpsLocker -srcfolder dist/tmp/dmg -ov -format UDZO "dist/OpsLocker-$VERSION-mac.dmg"
  fi
fi
echo "Made $APP"
