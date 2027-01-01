#!/usr/bin/env bash
# Builds the small FFmpeg that SLEM ships: it reads any audio or video file and
# writes a WAV. No outside libraries, so it is LGPL 2.1+ and its source is one
# archive.
#
#   build-ffmpeg.sh OUTDIR
#
# OUTDIR gets ffmpeg.exe, the licence files and SOURCE.txt. The matching source
# archive is written to dist/. Set CROSS= (empty) to build for this machine.
set -euo pipefail
mkdir -p "$1"
out=$(cd "$1" && pwd)
cd "$(dirname "$0")/.."

# A commit on FFmpeg's release/9.1 branch. Git checks its contents by this hash.
commit=8012bd6348d71fba31006a7eb94d8d9c3b877be2
repo=https://github.com/FFmpeg/FFmpeg.git
cross=${CROSS-x86_64-w64-mingw32-}
archive=ffmpeg-source-${commit:0:10}.tar.gz

flags=(
  --disable-autodetect --disable-network --disable-debug --disable-doc
  --disable-ffplay --disable-ffprobe --disable-avdevice --disable-swscale
  --disable-x86asm
  --disable-encoders --enable-encoder=pcm_s16le
  --disable-muxers --enable-muxer=wav
  --disable-protocols --enable-protocol=file,pipe
)
exe=ffmpeg
if [ -n "$cross" ]; then
  exe=ffmpeg.exe
  flags+=(--enable-cross-compile "--cross-prefix=$cross" --arch=x86_64 --target-os=mingw32
    --disable-pthreads --enable-w32threads --extra-ldflags=-static)
fi

cache=$PWD/dist/cache
src=$cache/ffmpeg-src
if [ "$(git -C "$src" rev-parse HEAD 2>/dev/null || true)" != "$commit" ]; then
  rm -rf "$src" && mkdir -p "$src"
  git -C "$src" init -q
  git -C "$src" fetch -q --depth 1 "$repo" "$commit"
  git -C "$src" -c advice.detachedHead=false checkout -q FETCH_HEAD
fi
git -C "$src" archive --format=tar --prefix="ffmpeg-${commit:0:10}/" HEAD | gzip -n > "dist/$archive"

# Rebuild only when the commit or the flags change.
key=$(printf '%s ' "$commit" "${flags[@]}" | git hash-object --stdin)
build=$cache/ffmpeg-build-$key
if [ ! -f "$build/$exe" ]; then
  rm -rf "$build" && mkdir -p "$build"
  (cd "$build" && "$src/configure" "${flags[@]}" >configure.log && make -j"$(getconf _NPROCESSORS_ONLN)" >make.log) ||
    { tail -30 "$build/ffbuild/config.log" >&2; exit 1; }
fi

cp "$build/$exe" "$src/COPYING.LGPLv2.1" "$src/LICENSE.md" "$out/"
cat > "$out/SOURCE.txt" <<TXT
FFmpeg, licensed under the LGPL 2.1 or later, built without changes.

Source:  $archive, attached to the SLEM release you downloaded this from
         (also $repo at commit $commit)
Build:   scripts/build-ffmpeg.sh in https://github.com/Augiro/slem
Options: ${flags[*]}
TXT
