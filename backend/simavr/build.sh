#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Build the simavr backend for one target (called by bin/build-fw.sh).
#
# Usage: backend/simavr/build.sh TARGET --mcu MCU --src DIR --out DIR --commit SHA
#   TARGET  a line of backend/boards.def, or test/NAME for
#           backend/<mcu>/test/NAME.c
#   --mcu   attiny1634 or attiny85; chips.h says what differs
#   --src   the exported Anduril tree (patched, if any)
#   --out   gets anduril-host, build-record.txt and the AVR files
#
# 1. The AVR image: Anduril's own ./make (backend/avr-image.sh).
# 2. simavr at the commit in simavr.lock with patches/*.patch, as a static
#    library under build/simavr/, built once per lock and patch state.
# 3. Image, symbols, backend and simavr in one executable.
# Env: AVR_IMAGE; SIMAVR_DIR, a simavr checkout to take the commit from.
set -euo pipefail
die() { echo "build-simavr: $*" >&2; exit 1; }

HERE="$(cd "$(dirname "$0")" && pwd)"; ROOT="$(cd "$HERE/../.." && pwd)"
TARGET="$1"; shift
SRC="" OUT="" COMMIT="" MCU=""
while [ $# -gt 0 ]; do
    case "$1" in
        --src) SRC="$2" ;; --out) OUT="$2" ;; --commit) COMMIT="$2" ;; --mcu) MCU="$2" ;;
        *) die "unknown option $1" ;;
    esac
    shift 2
done
CC="${CC:-gcc}"
# the light whose wiring a test program borrows, unless it names another ("board: TARGET")
case "$MCU" in
    attiny1634) BOARD=hank/emisar-d4k-3ch ;;
    attiny85) BOARD=hank/emisar-d4s ;;
    *) die "no chip ${MCU:-given (--mcu)} in this backend" ;;
esac
[ "${TARGET#test/}" != "$TARGET" ] || BOARD="$TARGET"
. "$ROOT/backend/avr-image.sh"
BOARD="$(test_board "$TARGET" "$ROOT/backend/$MCU" "$BOARD")"

# ---- the AVR image, and the device headers that simavr's cores include
avr_image "$TARGET" "$ROOT/backend/$MCU" "$MCU" 8000000 "$HEADERS_CLASSIC"
python3 "$HERE/gen_image.py" "$ROOT/backend/boards.def" "$MCU" "$BOARD" "$TARGET" "$OUT/avr.bin" "$OUT/avr.nm" > "$OUT/image.c" || die "no image for $TARGET"

# ---- simavr
lockval() { sed -n "s/^$1[[:space:]]*=[[:space:]]*//p" "$ROOT/simavr.lock" | tail -1; }
URL="$(lockval url)" SCOMMIT="$(lockval commit)"
[ -n "$URL" ] && [ -n "$SCOMMIT" ] || die "simavr.lock needs url and commit"
PATCHES=("$HERE"/patches/*.patch)
KEY="$(cat "${PATCHES[@]}" "$OUT"/avr/iot*.h "$HERE/build.sh" | sha256sum | cut -c1-8)"
LIB="$ROOT/build/simavr/${SCOMMIT:0:12}-$KEY"
if [ ! -f "$LIB/libsimavr.a" ]; then
    mkdir -p "$ROOT/build/simavr"
    W="$(mktemp -d "$ROOT/build/simavr/tmp.XXXXXX")"; trap 'rm -rf "$W"' EXIT
    if [ -n "${SIMAVR_DIR:-}" ]; then
        G="$SIMAVR_DIR"
        git -C "$G" cat-file -e "$SCOMMIT^{commit}" 2>/dev/null || die "commit $SCOMMIT not in SIMAVR_DIR=$G"
    else
        G="$ROOT/build/simavr/git"
        [ -d "$G" ] || git init -q --bare "$G"
        git -C "$G" cat-file -e "$SCOMMIT^{commit}" 2>/dev/null || git -C "$G" fetch -q --depth 1 "$URL" "$SCOMMIT" \
            || die "cannot fetch simavr commit $SCOMMIT from $URL"
    fi
    mkdir "$W/src" "$W/obj" "$W/inc" "$W/inc/avr"
    git -C "$G" archive "$SCOMMIT" simavr | tar -x -C "$W/src"
    for p in "${PATCHES[@]}"; do
        patch -d "$W/src" -p1 --batch --forward --no-backup-if-mismatch -r - < "$p" > "$W/patch.log" 2>&1 \
            || { cat "$W/patch.log" >&2; die "simavr patch $(basename "$p") does not apply to simavr ${SCOMMIT:0:12}"; }
    done
    cp "$OUT"/avr/iot*.h "$W/inc/avr/"
    # what simavr's Makefile generates, for these two cores
    printf '#pragma once\n#define CONFIG_SIMAVR_VERSION "%s"\n#define CONFIG_TINY1634 1\n#define CONFIG_TINY85 1\n' "${SCOMMIT:0:12}" > "$W/inc/sim_core_config.h"
    printf '#pragma once\n#include "sim_core_config.h"\nextern avr_kind_t tiny1634;\nextern avr_kind_t tiny85;\nextern avr_kind_t * avr_kind[];\n#ifdef AVR_KIND_DECL\navr_kind_t * avr_kind[] = { &tiny1634, &tiny85, NULL };\n#endif\n' > "$W/inc/sim_core_decl.h"
    # without the command line tool; without HAVE_LIBELF the ELF loader needs no libelf
    ls "$W"/src/simavr/sim/*.c | grep -v '/run_avr\.c$' > "$W/files"
    printf '%s\n' "$W"/src/simavr/cores/sim_{tiny1634,tiny85,tinyx5}.c >> "$W/files"
    (cd "$W/obj" && xargs -P "$(nproc)" -n 4 "$CC" -c -O2 -w -std=gnu99 -I"$W/inc" -I"$W/src/simavr/sim" -I"$W/src/simavr/cores" < "$W/files") \
        > "$W/cc.log" 2>&1 || { tail -20 "$W/cc.log" >&2; die "simavr does not compile"; }
    ar rcs "$W/libsimavr.a" "$W"/obj/*.o
    mkdir "$W/lib" && mv "$W/libsimavr.a" "$W/lib/"
    cp -r "$W/src/simavr/sim" "$W/lib/include" && cp "$W"/src/simavr/cores/*.h "$W"/inc/*.h "$W/lib/include/"
    mv -T "$W/lib" "$LIB" 2>/dev/null || [ -f "$LIB/libsimavr.a" ] || die "cannot store $LIB"
fi

# ---- the executable
RT="$SRC/arch/host/runtime"
"$CC" -O2 -g -Wall -Wextra -std=gnu11 -DHOST_TARGET="\"$TARGET\"" -DHOST_COMMIT="\"$COMMIT\"" \
    -I"$HERE" -I"$RT" -I"$LIB/include" -o "$OUT/anduril-host" \
    "$HERE/main.c" "$OUT/image.c" "$RT"/{bus,simbus_codec,noise}.c "$LIB/libsimavr.a" -lm > "$OUT/link.log" 2>&1 \
    || { tail -30 "$OUT/link.log" >&2; die "the backend does not compile (log: $OUT/link.log)"; }
{
    printf 'target %s\nmcu %s\ncommit %s\nbackend simavr\nsimavr %s\n' "$TARGET" "$MCU" "$COMMIT" "$SCOMMIT"
    for p in "${PATCHES[@]}"; do printf 'simavr-patch %s sha256:%s\n' "$(basename "$p")" "$(sha256sum < "$p" | cut -d' ' -f1)"; done
    printf 'avr-gcc %s\nimage sha256:%s\nbinary %s\n' "$(cat "$OUT/avr-gcc.version")" "$(sha256sum < "$OUT/avr.bin" | cut -d' ' -f1)" "$OUT/anduril-host"
} > "$OUT/build-record.txt"
