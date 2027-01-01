#!/usr/bin/env bash
# Builds dist/slem-windows-x64.zip. Works on macOS and Linux with mingw-w64.
set -euo pipefail
cd "$(dirname "$0")/.."

version=${VERSION:-0.1.1}
out=dist/SLEM
cache=dist/cache
export CGO_ENABLED=1 GOOS=windows GOARCH=amd64
export CC=${CC:-x86_64-w64-mingw32-gcc}
windres=${WINDRES:-x86_64-w64-mingw32-windres}

rm -rf "$out" dist/slem-windows-x64.zip
mkdir -p "$out"

(cd cmd/slem && "$windres" -O coff -i slem.rc -o rsrc_windows_amd64.syso)
go build -trimpath -tags production \
  -ldflags "-s -w -H windowsgui -X main.version=$version -extldflags=-static" \
  -o "$out/slem.exe" ./cmd/slem
go build -trimpath -ldflags "-s -w -extldflags=-static" -o "$out/slemprobe.exe" ./cmd/slemprobe

scripts/build-ffmpeg.sh "$out/ffmpeg"
scripts/licenses.sh "$out/licenses"

cp README.md TESTING.md LICENSE "$out/"
(cd dist && zip -qr slem-windows-x64.zip SLEM)
ls -lh dist/slem-windows-x64.zip
