#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Check that the fork's host-build changes leave the AVR firmware unchanged:
# build TARGET with avr-gcc from the trunk base and from the fork commit and
# compare the hex files byte for byte (design D9).
#
# Usage: bin/check-avr-identical.sh TARGET [REF]
#   TARGET  e.g. hank/emisar-d3aa
#   REF     fork commit to check (default: the commit in anduril.lock,
#           or sil-host when there is no lock file)
# Env: ANDURIL_DIR  fork clone (default: repo from anduril.lock, else ~/anduril-fork)
#      BASE         trunk commit to compare against (default: trunk)
#      AVR_IMAGE    docker image with avr-gcc (default anduril-build:latest)
# The fork clone is only read (git archive); builds run in build/avr-check/.
set -euo pipefail

die() { echo "check-avr-identical: $*" >&2; exit 1; }
HERE="$(cd "$(dirname "$0")/.." && pwd)"
TARGET="${1:?usage: bin/check-avr-identical.sh TARGET [REF]}"
REF="${2:-}"
LOCK="$HERE/anduril.lock"
lockval() { [ -f "$LOCK" ] && sed -n "s/^$1 *= *//p" "$LOCK" | head -1 || true; }
REPO="${ANDURIL_DIR:-$(lockval repo)}"
REPO="${REPO:-$HOME/anduril-fork}"
REPO="${REPO/#\~/$HOME}"
[ -n "$REF" ] || REF="$(lockval commit)"
REF="${REF:-sil-host}"
BASE="${BASE:-trunk}"
IMAGE="${AVR_IMAGE:-anduril-build:latest}"

[ -d "$REPO/.git" ] || die "not a git clone: $REPO"
[ -d "$REPO/arch/dfp/avrdd" ] || die "DFP missing in $REPO/arch/dfp (copy it from ~/anduril)"
WORK="$HERE/build/avr-check"
NAME="${TARGET//\//-}"

build_one() {   # $1 = label, $2 = commit
    local dir="$WORK/$1"
    rm -rf "$dir"; mkdir -p "$dir"
    git -C "$REPO" archive "$2" | tar -x -C "$dir"
    cp -a "$REPO/arch/dfp" "$dir/arch/"
    docker run --rm --user "$(id -u):$(id -g)" -v "$dir:/src" -w /src "$IMAGE" \
        ./make "$TARGET" > "$WORK/$1.log" 2>&1 || { tail -20 "$WORK/$1.log"; die "AVR build of $1 failed"; }
    # upstream names hex files anduril.<model>.<target>.hex since late 2026
    local hex
    hex="$(ls "$dir"/hex/anduril.$NAME.hex "$dir"/hex/anduril.*.$NAME.hex 2>/dev/null | head -1)"
    [ -n "$hex" ] && [ -f "$hex" ] || die "no hex for $TARGET in $1 (log: $WORK/$1.log)"
    echo "$hex"
}

BASE_SHA="$(git -C "$REPO" rev-parse --short=12 "$BASE^{commit}")"
REF_SHA="$(git -C "$REPO" rev-parse --short=12 "$REF^{commit}")"
mkdir -p "$WORK"
echo "== AVR build of $TARGET: base $BASE_SHA vs fork $REF_SHA ($IMAGE)"
H1="$(build_one base "$BASE_SHA")"
H2="$(build_one fork "$REF_SHA")"
S1="$(sha256sum < "$H1" | cut -c1-16)"; S2="$(sha256sum < "$H2" | cut -c1-16)"
echo "   base  $S1  $(wc -c < "$H1") bytes"
echo "   fork  $S2  $(wc -c < "$H2") bytes"
if cmp -s "$H1" "$H2"; then
    echo "IDENTICAL: $TARGET hex is byte-identical"
else
    echo "DIFFERENT: $TARGET hex differs (cmp $H1 $H2)"
    exit 1
fi
