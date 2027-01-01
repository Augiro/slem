#!/usr/bin/env bash
# Collects the licence texts of everything linked into the Windows programs.
#
#   licenses.sh OUTDIR
set -euo pipefail
mkdir -p "$1"
out=$(cd "$1" && pwd)
cd "$(dirname "$0")/.."

cp third_party/licenses/*.txt "$out/"

# For each linked package, take the licence files from its folder up to the
# root of its module.
GOOS=windows GOARCH=amd64 CGO_ENABLED=1 go list -deps -tags production \
  -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Dir}}|{{$.Dir}}{{end}}{{end}}' \
  ./cmd/slem ./cmd/slemprobe |
  while IFS='|' read -r module root dir; do
    found=
    while :; do
      for f in "$dir"/LICEN[CS]E* "$dir"/COPYING* "$dir"/NOTICE*; do
        [ -f "$f" ] || continue
        found=1
        rel=${dir#"$root"}
        mkdir -p "$out/$module$rel"
        cp -f "$f" "$out/$module$rel/"
        chmod u+w "$out/$module$rel/${f##*/}"
      done
      [ "$dir" = "$root" ] && break
      dir=$(dirname "$dir")
    done
    [ -n "$found" ] || { echo "no licence found for $module" >&2; exit 1; }
  done
