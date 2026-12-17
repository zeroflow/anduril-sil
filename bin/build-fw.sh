#!/usr/bin/env bash
# Build a host firmware from the fork commit pinned in anduril.lock (design D9).
#
# Usage: bin/build-fw.sh TARGET [--ubsan]
#        bin/build-fw.sh --fake [--ubsan]
#        bin/build-fw.sh --test
#   TARGET   e.g. hank/emisar-d3aa
#   --fake   the runtime with the fork's test firmware (arch/host/test/fake_fw.c)
#   --ubsan  the UBSan variant (abort on the first report)
#   --test   run the fork's C unit tests and the C codec test against
#            protocol/vectors/frames.tsv on the pinned commit (never skipped)
#
# The commit is exported with `git archive` into build/<sha>/<target>[-ubsan]/src;
# the gitignored DFP (arch/dfp/avrdd) is copied from the checkout. The fork's
# bin/build-host.sh then builds build/<sha>/<target>[-ubsan]/anduril-host and a
# build-record.txt that names the commit and the target. Nothing in the checkout
# changes. A build whose binary is newer than anduril.lock is skipped.
# The last line of the output is the binary's path.
# Env: ANDURIL_DIR overrides the lock's repo.
set -euo pipefail

die() { echo "build-fw: $*" >&2; exit 1; }
usage() { sed -n '4,11p' "$0" | sed 's/^# \{0,1\}//' >&2; exit 2; }

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
LOCK="$ROOT/anduril.lock"

TARGET="" UBSAN=0 FAKE=0 TEST=0
while [ $# -gt 0 ]; do
    case "$1" in
        --ubsan) UBSAN=1 ;;
        --fake) FAKE=1 ;;
        --test) TEST=1 ;;
        -h|--help) usage ;;
        -*) die "unknown option $1" ;;
        *) [ -z "$TARGET" ] || die "more than one target"; TARGET="$1" ;;
    esac
    shift
done
if [ "$FAKE" = 1 ] || [ "$TEST" = 1 ]; then
    [ -z "$TARGET" ] || die "--fake and --test take no target"
    [ "$FAKE$TEST" != 11 ] || die "--fake or --test, not both"
    TARGET="fake"; [ "$TEST" = 1 ] && TARGET="test"
fi
[ -n "$TARGET" ] || usage

[ -f "$LOCK" ] || die "no $LOCK"
lockval() { sed -n "s/^$1[[:space:]]*=[[:space:]]*//p" "$LOCK" | tail -1; }
REPO="${ANDURIL_DIR:-$(lockval repo)}"
REPO="${REPO/#\~/$HOME}"
COMMIT="$(lockval commit)"
[ -n "$REPO" ] && [ -n "$COMMIT" ] || die "anduril.lock needs repo and commit"
[ -d "$REPO" ] || die "fork checkout not found: $REPO (set ANDURIL_DIR)"
SHA="$(git -C "$REPO" rev-parse --verify --quiet "$COMMIT^{commit}")" \
    || die "commit $COMMIT not in $REPO (fetch it, or fix anduril.lock)"

SUFFIX=""; [ "$UBSAN" = 1 ] && SUFFIX="-ubsan"
OUT="$ROOT/build/$SHA/$TARGET$SUFFIX"
BIN="$OUT/anduril-host"
if [ "$TEST" = 0 ] && [ -x "$BIN" ] && [ "$BIN" -nt "$LOCK" ] && [ -f "$OUT/build-record.txt" ]; then
    echo "build-fw: up to date: $TARGET$SUFFIX @ ${SHA:0:7}" >&2
    echo "$BIN"
    exit 0
fi

DFP="$REPO/arch/dfp/avrdd"
[ -d "$DFP" ] || die "DFP not found: $DFP (copy arch/dfp/avrdd from ~/anduril)"

echo "build-fw: $TARGET$SUFFIX @ ${SHA:0:7} -> ${OUT#$ROOT/}" >&2
rm -rf "$OUT"
mkdir -p "$OUT/src/arch/dfp"
git -C "$REPO" archive --format=tar "$SHA" | tar -x -C "$OUT/src"
cp -R "$DFP" "$OUT/src/arch/dfp/"

ARGS=(--out "$OUT" --commit "$SHA")
[ "$UBSAN" = 1 ] && ARGS+=(--ubsan)
if [ "$TEST" = 1 ]; then
    ARGS=(--test --out "$OUT" --vectors "$ROOT/protocol/vectors/frames.tsv")
elif [ "$FAKE" = 1 ]; then
    ARGS=(--fake "${ARGS[@]}")
else
    ARGS=("$TARGET" "${ARGS[@]}")
fi
if [ "$TEST" = 1 ]; then
    rc=0
    (cd "$OUT/src" && bin/build-host.sh "${ARGS[@]}") > "$OUT/build-fw.log" 2>&1 || rc=$?
    grep -E '^(==|unit_|[0-9]+ passed)|FAIL' "$OUT/build-fw.log" || true
    [ "$rc" = 0 ] || die "C tests failed on ${SHA:0:7} (log: ${OUT#$ROOT/}/build-fw.log)"
    exit 0
fi
if ! (cd "$OUT/src" && bin/build-host.sh "${ARGS[@]}") > "$OUT/build-fw.log" 2>&1; then
    tail -30 "$OUT/build-fw.log" >&2
    die "build failed (log: ${OUT#$ROOT/}/build-fw.log)"
fi
[ -x "$BIN" ] || die "no binary at $BIN"
cat "$OUT/build-record.txt" >&2
echo "$BIN"
