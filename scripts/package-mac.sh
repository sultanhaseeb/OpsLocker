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
for arch in $ARCHS; do
  out="dist/tmp/opslocker-$arch"
  if [ "$(uname -s)" = Darwin ]; then
    export MACOSX_DEPLOYMENT_TARGET=13.0 CGO_CFLAGS=-mmacosx-version-min=13.0 CGO_LDFLAGS=-mmacosx-version-min=13.0
    # Touch ID needs Swift, so compile that part first and link it into the app.
    touch="$PWD/dist/tmp/touchid-$arch.a"
    swiftc -O -swift-version 5 -parse-as-library -emit-library -static -module-name touchid \
      -target "${arch/amd64/x86_64}-apple-macos13.0" -o "$touch" internal/touchid/touchid.swift
    swift_libs="$(dirname "$(dirname "$(xcrun --find swiftc)")")/lib/swift/macosx"
    rm -f "$out" # Go does not notice changes in the Swift part
    CGO_LDFLAGS="$CGO_LDFLAGS $touch -L$swift_libs -L$(xcrun --show-sdk-path)/usr/lib/swift" \
      CGO_ENABLED=1 GOOS=darwin GOARCH="$arch" go build -trimpath -tags "production touchid" -ldflags "$FLAGS" -o "$out" .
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
rm -rf "$APP/Contents/Helpers" # from versions before Touch ID was part of the app
cp build/appicon.icns LICENSE THIRD_PARTY_NOTICES.md "$APP/Contents/Resources/"
sed "s/@VERSION@/$VERSION/g" build/Info.plist > "$APP/Contents/Info.plist"

if [ "$(uname -s)" = Darwin ]; then
  # "-" signs without an Apple account. Set SIGN_ID to a Developer ID to
  # avoid the warning on other people's Macs.
  if [ -n "${SIGN_ID:-}" ]; then
    codesign --force --options runtime --sign "$SIGN_ID" "$APP"
  else
    # Without this requirement every build is a different app to macOS. It then keeps
    # the reminders that an older build left when it closed, and the new one can't
    # cancel them.
    id="$(plutil -extract CFBundleIdentifier raw "$APP/Contents/Info.plist")"
    codesign --force --options runtime --sign - -r="designated => identifier \"$id\"" "$APP"
  fi
  if [ -n "${DMG:-}" ]; then
    mkdir -p dist/tmp/dmg
    cp -R "$APP" dist/tmp/dmg/
    ln -sfn /Applications dist/tmp/dmg/Applications
    hdiutil create -volname OpsLocker -srcfolder dist/tmp/dmg -ov -format UDZO "dist/OpsLocker-$VERSION-mac.dmg"
  fi
fi
echo "Made $APP"
