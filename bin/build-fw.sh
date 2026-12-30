#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Build a firmware for the bench from the fork commit pinned in anduril.lock.
# The target's MCU selects the backend: the fork's host build (avr32dd20,
# attiny1616), or the AVR image in the emulator yasimavr, backend/yasimavr (all
# four), or on request in simavr, backend/simavr (attiny1634 and attiny85).
#
# Usage: bin/build-fw.sh TARGET [--backend NAME] [--ubsan] [--patch FILE [--reverse]]
#        bin/build-fw.sh TARGET --backends
#        bin/build-fw.sh --fake [--ubsan]
#        bin/build-fw.sh --test
#        bin/build-fw.sh --simavr-test [MCU/]NAME | --yasimavr-test [MCU/]NAME
#   TARGET   e.g. hank/emisar-d3aa
#   --backend  host: the host build; simavr or yasimavr: the AVR image in that
#            emulator; avr: the same as yasimavr. Default: the host build where
#            the MCU has one, else yasimavr. The other one is built into
#            build/<sha>/<target>@NAME/, with NAME simavr, or avr where the
#            target has one emulator
#   --backends  print the backends of TARGET and exit, the default first
#   --fake   the runtime with the fork's test firmware (arch/host/test/fake_fw.c)
#   --ubsan  the UBSan variant (abort on the first report)
#   --test   run the fork's C unit tests and the C codec test against
#            protocol/vectors/frames.tsv on the pinned commit (never skipped)
#   --simavr-test  the AVR test program backend/MCU/test/NAME.c in simavr, on an
#            attiny1634 or on the MCU given (attiny85)
#   --yasimavr-test  the same with backend/yasimavr/test/NAME.c in yasimavr, on
#            an attiny1616 or on the MCU given (attiny1634, attiny85: the
#            same programs as --simavr-test)
#   --patch  apply FILE (patch -p1) to the exported tree, --reverse with -R;
#            built into build/<sha>/<target>+p<hash8>[-r]/
#
# The commit is exported with `git archive` into build/<sha>/<target>[-ubsan]/src;
# the headers of the gitignored device packs (arch/dfp/*/include) are copied
# from the checkout. The fork's
# bin/build-host.sh then builds build/<sha>/<target>[-ubsan]/anduril-host and a
# build-record.txt that names the commit and the target. Nothing in the checkout
# changes. A build whose binary is newer than anduril.lock (and the patch) is
# skipped. The last line of the output is the binary's path.
# The lock's `url` names the public fork; it is not fetched here, but named
# when the checkout or the commit is missing.
# Env: ANDURIL_DIR overrides the lock's repo.
set -euo pipefail

die() { echo "build-fw: $*" >&2; exit 1; }
usage() { sed -n '7,32p' "$0" | sed 's/^# \{0,1\}//' >&2; exit 2; }

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
LOCK="$ROOT/anduril.lock"

TARGET="" UBSAN=0 FAKE=0 TEST=0 PATCH="" REVERSE=0 WANT="" LIST=0
while [ $# -gt 0 ]; do
    case "$1" in
        --ubsan) UBSAN=1 ;;
        --patch) PATCH="${2:?--patch needs a file}"; shift ;;
        --reverse) REVERSE=1 ;;
        --backend) WANT="${2:?--backend needs a name}"; shift
            case "$WANT" in host|avr|simavr|yasimavr) ;; *) die "--backend must be host, avr, simavr or yasimavr, not $WANT" ;; esac ;;
        --backends) LIST=1 ;;
        --fake) FAKE=1 ;;
        --test) TEST=1 ;;
        --simavr-test) [ -z "$TARGET" ] || die "more than one target"; TARGET="test/${2:?--simavr-test needs a name}"; shift ;;
        --yasimavr-test) [ -z "$TARGET" ] || die "more than one target"; TARGET="yasimavr-test/${2:?--yasimavr-test needs a name}"; shift ;;
        -h|--help) usage ;;
        -*) die "unknown option $1" ;;
        *) [ -z "$TARGET" ] || die "more than one target"; TARGET="$1" ;;
    esac
    shift
done
if [ "$FAKE" = 1 ] || [ "$TEST" = 1 ]; then
    [ -z "$TARGET" ] || die "--fake and --test take no target"
    [ "$FAKE$TEST" != 11 ] || die "--fake or --test, not both"
    [ "${WANT:-host}" = host ] || die "--fake and --test are host builds"
    TARGET="fake"; [ "$TEST" = 1 ] && TARGET="test"
fi
[ -n "$TARGET" ] || usage
[ "$REVERSE" = 0 ] || [ -n "$PATCH" ] || die "--reverse needs --patch"
if [ -n "$PATCH" ]; then
    [ "$FAKE$TEST" = 00 ] || die "--patch builds a target, not --fake or --test"
    [ -f "$PATCH" ] || die "no such patch: $PATCH"
    PATCH="$(cd "$(dirname "$PATCH")" && pwd)/$(basename "$PATCH")"
fi

[ -f "$LOCK" ] || die "no $LOCK"
lockval() { sed -n "s/^$1[[:space:]]*=[[:space:]]*//p" "$LOCK" | tail -1; }
REPO="${ANDURIL_DIR:-$(lockval repo)}"
REPO="${REPO/#\~/$HOME}"
COMMIT="$(lockval commit)"
URL="$(lockval url)"
FROM=""; [ -n "$URL" ] && FROM=" (clone $URL)"
[ -n "$REPO" ] && [ -n "$COMMIT" ] || die "anduril.lock needs repo and commit"
[ -d "$REPO" ] || die "fork checkout not found: $REPO$FROM (set ANDURIL_DIR)"
SHA="$(git -C "$REPO" rev-parse --verify --quiet "$COMMIT^{commit}")" \
    || die "commit $COMMIT not in $REPO (fetch it${URL:+ from $URL}, or fix anduril.lock)"

# the backend; a target the fork does not have is reported by its build script
BACKEND=host DIR="$TARGET" MCU=""
if [ "$FAKE$TEST" = 00 ]; then
    case "$TARGET" in
        test/*) MCU=attiny1634 WANT=simavr NAME="${TARGET#*/}"
            case "$NAME" in */*) MCU="${NAME%%/*}" NAME="${NAME#*/}" ;; esac
            TARGET="test/$NAME" ;;
        yasimavr-test/*) MCU=attiny1616 WANT=yasimavr DIR="$TARGET" NAME="${TARGET#*/}"
            case "$NAME" in */*) MCU="${NAME%%/*}" NAME="${NAME#*/}" ;; esac
            TARGET="test/$NAME" ;;
        *) D="$TARGET"  # a variant in a subdirectory shares its light's arch file, as in Anduril's detect-mcu.sh
            while [ -z "$MCU" ] && [ "$D" != . ]; do
                MCU="$(git -C "$REPO" show "$SHA:hw/$D/arch" 2>/dev/null | head -1)" || true
                D="$(dirname "$D")"
            done ;;
    esac
    if [ "$LIST" = 1 ]; then
        case "$MCU" in attiny1634|attiny85) echo yasimavr simavr ;; attiny1616|avr32dd20) echo host avr ;; ?*) echo host ;; esac
        exit 0
    fi
    case "$MCU:$WANT" in
        attiny1634:host|attiny85:host) die "MCU $MCU ($TARGET) has no host build, only the AVR image" ;;
        attiny1634:simavr|attiny85:simavr) BACKEND=simavr; [ "${TARGET#test/}" != "$TARGET" ] || DIR="$TARGET@simavr" ;;
        attiny1634:*|attiny85:*) BACKEND=yasimavr ;;
        attiny1616:*avr|avr32dd20:*avr) BACKEND=yasimavr; [ "${TARGET#test/}" != "$TARGET" ] || DIR="$TARGET@avr"
            [ "$WANT" != simavr ] || die "MCU $MCU ($TARGET) is not in simavr, only in yasimavr" ;;
        attiny1616:*|avr32dd20:*|:*) ;;
        *) die "MCU $MCU ($TARGET) has no backend" ;;
    esac
    case "$MCU:$TARGET" in
        *:test/*) ;;
        attiny1634:*|attiny85:*) grep -qE "^$TARGET[[:space:]]" "$ROOT/backend/boards.def" \
            || die "target $TARGET ($MCU) has no line in backend/boards.def, which says how the light is wired" ;;
    esac
fi
[ "$UBSAN" = 0 ] || [ "$BACKEND" = host ] || die "--ubsan exists for host builds only; this is the AVR image of $TARGET in $BACKEND"

SUFFIX=""; [ "$UBSAN" = 1 ] && SUFFIX="-ubsan"
PSUFFIX="" PHASH=""
if [ -n "$PATCH" ]; then
    PHASH="$(sha256sum < "$PATCH" | cut -c1-8)"
    PSUFFIX="+p$PHASH"; [ "$REVERSE" = 1 ] && PSUFFIX="$PSUFFIX-r"
fi
NAME="$DIR$PSUFFIX$SUFFIX"
OUT="$ROOT/build/$SHA/$NAME"
BIN="$OUT/anduril-host"
if [ "$TEST" = 0 ] && [ -x "$BIN" ] && [ "$BIN" -nt "$LOCK" ] && [ -f "$OUT/build-record.txt" ] \
        && { [ -z "$PATCH" ] || [ "$BIN" -nt "$PATCH" ]; } \
        && { [ "$BACKEND" = host ] || [ -z "$(find "$ROOT/$BACKEND.lock" "$ROOT/backend/$BACKEND" "$ROOT"/backend/{avr-image.sh,boards.def,attiny1634,attiny85} -newer "$BIN" -print -quit)" ]; } \
        && { [ "$BACKEND" != yasimavr ] || [ -e "$OUT/emulator/ok" ]; }; then
    echo "build-fw: up to date: $NAME @ ${SHA:0:7}" >&2
    echo "$BIN"
    exit 0
fi

# the header directories of the installed device packs; the fork's
# build-host.sh picks the one of the target's MCU and names a missing one
DFPS=()
for d in "$REPO"/arch/dfp/*/include; do [ -d "$d" ] && DFPS+=("$(basename "$(dirname "$d")")"); done
[ "${#DFPS[@]}" -gt 0 ] || [ "$MCU" = attiny1634 ] || [ "$MCU" = attiny85 ] || die "no device packs in $REPO/arch/dfp (run ./make dfp there, or copy avrdd and attiny1616)"

echo "build-fw: $NAME @ ${SHA:0:7} -> ${OUT#$ROOT/}" >&2
rm -rf "$OUT"
mkdir -p "$OUT/src/arch/dfp"
git -C "$REPO" archive --format=tar "$SHA" | tar -x -C "$OUT/src"
if [ "$BACKEND" = yasimavr ] && [ "$MCU" != attiny1634 ] && [ "$MCU" != attiny85 ]; then
    # avr-gcc needs its part of the pack too
    PACK="$MCU"; [ "$MCU" != avr32dd20 ] || PACK=avrdd
    DEV="$REPO/arch/dfp/$PACK/gcc/dev/$MCU"
    [ -d "$DEV" ] || die "device pack $PACK not installed: no $DEV (run ./make dfp there)"
    mkdir -p "$OUT/src/arch/dfp/$PACK/gcc/dev"
    cp -R "$DEV" "$OUT/src/arch/dfp/$PACK/gcc/dev/"
fi
for d in "${DFPS[@]}"; do
    mkdir -p "$OUT/src/arch/dfp/$d"
    cp -R "$REPO/arch/dfp/$d/include" "$OUT/src/arch/dfp/$d/"
done
if [ -n "$PATCH" ]; then
    # patch, not git apply: git apply skips paths inside this work tree
    PARGS=(-p1 --batch --forward --no-backup-if-mismatch -r -); [ "$REVERSE" = 1 ] && PARGS=(-p1 --batch -R --no-backup-if-mismatch -r -)
    if ! patch -d "$OUT/src" "${PARGS[@]}" < "$PATCH" > "$OUT/patch.log" 2>&1; then
        cat "$OUT/patch.log" >&2
        rejected="$(awk '/^patching file /{f=$3} /FAILED|can.t find file/{print f; exit}' "$OUT/patch.log")"
        rm -rf "$OUT"
        how=""; [ "$REVERSE" = 1 ] && how=" (reverse)"
        die "patch $(basename "$PATCH")$how does not apply to ${SHA:0:7}${rejected:+: rejected in $rejected}"
    fi
fi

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
if [ "$BACKEND" != host ]; then
    if ! "$ROOT/backend/$BACKEND/build.sh" "$TARGET" --mcu "$MCU" --src "$OUT/src" --out "$OUT" --commit "$SHA" > "$OUT/build-fw.log" 2>&1; then
        tail -30 "$OUT/build-fw.log" >&2
        die "build failed (log: ${OUT#$ROOT/}/build-fw.log)"
    fi
elif ! (cd "$OUT/src" && bin/build-host.sh "${ARGS[@]}") > "$OUT/build-fw.log" 2>&1; then
    tail -30 "$OUT/build-fw.log" >&2
    die "build failed (log: ${OUT#$ROOT/}/build-fw.log)"
fi
[ -x "$BIN" ] || die "no binary at $BIN"
[ "$BACKEND" != host ] || echo "backend host" >> "$OUT/build-record.txt"
if [ -n "$PATCH" ]; then
    DIRN="forward"; [ "$REVERSE" = 1 ] && DIRN="reverse"
    printf 'patch %s sha256:%s %s\n' "$(basename "$PATCH")" "$(sha256sum < "$PATCH" | cut -d' ' -f1)" "$DIRN" >> "$OUT/build-record.txt"
fi
cat "$OUT/build-record.txt" >&2
echo "$BIN"
