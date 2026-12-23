#!/usr/bin/env bash
# Makes the Windows .exe on Linux. Needs: binutils-mingw-w64-x86-64
. "$(dirname "$0")/common.sh"
x86_64-w64-mingw32-windres --preprocessor=gcc --preprocessor-arg=-E --preprocessor-arg=-xc -i build/windows.rc -O coff -o rsrc_windows_amd64.syso
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -tags production -ldflags "$FLAGS -H windowsgui" -o "dist/OpsLocker-$VERSION-windows.exe" .
