#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Spike: build two D3AA host firmwares from the fork commit in anduril.lock:
#   base  the lock commit as is
#   fix   the lock commit plus the aux-leds change of 048f504
#         (fix-aux-voltage-hysteresis, based on trunk 71fe301)
# Output: spike/aux-voltage-chatter/out/{base,fix}/anduril-host (gitignored).
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../.." && pwd)"
REPO="${ANDURIL_DIR:-$HOME/anduril-fork}"
SHA="$(sed -n 's/^commit[[:space:]]*=[[:space:]]*//p' "$ROOT/anduril.lock")"
FIX="${FIX_COMMIT:-048f504}"
TARGET=hank/emisar-d3aa

build() {  # name, patch-or-empty
    local out="$HERE/out/$1"
    rm -rf "$out"; mkdir -p "$out/src/arch/dfp"
    git -C "$REPO" archive --format=tar "$SHA" | tar -x -C "$out/src"
    cp -R "$REPO/arch/dfp/avrdd" "$out/src/arch/dfp/"
    if [ -n "$2" ]; then
        git -C "$REPO" diff "$FIX~1" "$FIX" -- ui/ | patch -d "$out/src" -p1 >&2
    fi
    (cd "$out/src" && bin/build-host.sh "$TARGET" --out "$out" --commit "$SHA") \
        > "$out/build.log" 2>&1 || { tail -20 "$out/build.log"; exit 1; }
    echo "$1: $out/anduril-host" >&2
}
build base ""
build fix yes
