#!/usr/bin/env bash
# Makes a .deb. Needs: libgtk-4-dev libwebkitgtk-6.0-dev
. "$(dirname "$0")/common.sh"
ARCH="$(dpkg --print-architecture)"
ROOT="$(mktemp -d)"
chmod 755 "$ROOT"
install -d "$ROOT/DEBIAN"
CGO_ENABLED=1 go build -trimpath -tags production -ldflags "$FLAGS" -o "dist/opslocker-linux-$ARCH" .
install -Dm755 "dist/opslocker-linux-$ARCH" "$ROOT/usr/bin/opslocker"
install -Dm644 build/opslocker.desktop "$ROOT/usr/share/applications/io.github.sultanhaseeb.opslocker.desktop"
install -Dm644 build/appicon.svg "$ROOT/usr/share/icons/hicolor/scalable/apps/opslocker.svg"
install -Dm644 LICENSE "$ROOT/usr/share/doc/opslocker/copyright"
install -Dm644 THIRD_PARTY_NOTICES.md "$ROOT/usr/share/doc/opslocker/THIRD_PARTY_NOTICES.md"
cat > "$ROOT/DEBIAN/control" <<EOF
Package: opslocker
Version: $VERSION
Architecture: $ARCH
Maintainer: Haseeb Sultan <102255189+sultanhaseeb@users.noreply.github.com>
Homepage: https://github.com/sultanhaseeb/OpsLocker
Depends: libgtk-4-1, libwebkitgtk-6.0-4
Section: utils
Priority: optional
Description: Servers, keys and logins, encrypted on this computer
 Keeps SSH keys, server addresses and website logins in one encrypted file, and
 connects to a server with one click. It has no account and uses no cloud.
EOF
dpkg-deb --root-owner-group --build "$ROOT" "dist/opslocker_${VERSION}_${ARCH}.deb"
