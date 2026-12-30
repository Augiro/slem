#!/usr/bin/env bash
# Builds dist/slem-windows-x64.zip. Works on macOS and Linux with mingw-w64.
set -euo pipefail
cd "$(dirname "$0")/.."

version=${VERSION:-0.1.0}
out=dist/SLEM
cache=dist/cache
ffmpeg_zip=ffmpeg-n9.1-latest-win64-lgpl-shared-9.1.zip
ffmpeg_base=https://github.com/BtbN/FFmpeg-Builds/releases/latest/download

export CGO_ENABLED=1 GOOS=windows GOARCH=amd64
export CC=${CC:-x86_64-w64-mingw32-gcc}
windres=${WINDRES:-x86_64-w64-mingw32-windres}

rm -rf "$out" dist/slem-windows-x64.zip
mkdir -p "$out/ffmpeg" "$cache"

(cd cmd/slem && "$windres" -O coff -i slem.rc -o rsrc_windows_amd64.syso)
go build -trimpath -tags production \
  -ldflags "-s -w -H windowsgui -X main.version=$version -extldflags=-static" \
  -o "$out/slem.exe" ./cmd/slem
go build -trimpath -ldflags "-s -w -extldflags=-static" -o "$out/slemprobe.exe" ./cmd/slemprobe

# ffmpeg is shipped unmodified; its build is checked against the published sum.
curl -sSfL -o "$cache/checksums.sha256" "$ffmpeg_base/checksums.sha256"
want=$(awk -v f="$ffmpeg_zip" '$2 == f {print $1}' "$cache/checksums.sha256")
[ -n "$want" ] || { echo "no checksum published for $ffmpeg_zip" >&2; exit 1; }
sha() { if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi | awk '{print $1}'; }
if [ ! -f "$cache/$ffmpeg_zip" ] || [ "$(sha "$cache/$ffmpeg_zip")" != "$want" ]; then
  curl -sSfL -o "$cache/$ffmpeg_zip" "$ffmpeg_base/$ffmpeg_zip"
fi
[ "$(sha "$cache/$ffmpeg_zip")" = "$want" ] || { echo "ffmpeg checksum mismatch" >&2; exit 1; }
rm -rf "$cache/ffmpeg" && mkdir -p "$cache/ffmpeg"
unzip -q "$cache/$ffmpeg_zip" -d "$cache/ffmpeg"
cp "$cache"/ffmpeg/*/bin/ffmpeg.exe "$cache"/ffmpeg/*/bin/*.dll "$cache"/ffmpeg/*/LICENSE.txt "$out/ffmpeg/"
printf 'Unmodified LGPL build of FFmpeg from https://github.com/BtbN/FFmpeg-Builds\nSource: https://ffmpeg.org\n' > "$out/ffmpeg/SOURCE.txt"

cp README.md TESTING.md LICENSE "$out/"
(cd dist && zip -qr slem-windows-x64.zip SLEM)
ls -lh dist/slem-windows-x64.zip
