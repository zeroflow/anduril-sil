#!/usr/bin/env bash
# Spike: build hank/emisar-d3aa (avr32dd20) from an unmodified Anduril tree
# with host gcc, and run it against a register mock with virtual time.
#
# Usage: ./build.sh [ANDURIL_DIR]        (default: ~/anduril)
# Env:   ANDURIL_REF   commit to build   (default: 71fe301, the pinned commit)
#        STAGES        space-separated subset of stages to run (default: all)
#
# The Anduril tree is only read: the pinned commit is exported with
# `git archive` into out/src (the working tree may be on another branch),
# and the gitignored DFP device header is copied from the working tree.
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ANDURIL="${1:-$HOME/anduril}"
ANDURIL="$(cd "$ANDURIL" && pwd)"
REF="${ANDURIL_REF:-71fe301}"
OUT="$HERE/out"
SRC="$OUT/src"
TARGET="hank/emisar-d3aa/anduril.h"
MCUNAME="avr32dd20"
DFP_HDR="$ANDURIL/arch/dfp/avrdd/include/avr/io${MCUNAME}.h"
STAGES="${STAGES:-export header headers build link harness scenario}"

CC="${CC:-gcc}"
log() { printf '== %s\n' "$*"; }
want() { [[ " $STAGES " == *" $1 "* ]]; }

mkdir -p "$OUT"

# ---------------------------------------------------------------- export
COMMIT="$(git -C "$ANDURIL" rev-parse --short=7 "$REF^{commit}")"
log "Anduril: $ANDURIL @ $COMMIT (ref $REF; working tree HEAD $(git -C "$ANDURIL" rev-parse --short=7 HEAD))"
echo "$COMMIT" > "$OUT/anduril-commit.txt"

if want export; then
    log "export $COMMIT -> out/src (git archive, read-only)"
    rm -rf "$SRC"
    mkdir -p "$SRC"
    git -C "$ANDURIL" archive "$COMMIT" | tar -x -C "$SRC"
    # scratch-copy patches (design D5 option 3); each one is a required fork hook
    shopt -s nullglob
    for p in "$HERE"/patches/*.patch; do
        log "scratch patch: $(basename "$p")"
        patch -s -p1 -d "$SRC" < "$p"
    done
    shopt -u nullglob
fi

# ---------------------------------------------------------------- header
GEN="$OUT/include"          # generated headers (rewritten device header)
if want header; then
    [ -f "$DFP_HDR" ] || { echo "DFP header not found: $DFP_HDR (run ./make dfp in Anduril)"; exit 1; }
    log "rewrite device header (D1) + layout asserts (D2)"
    mkdir -p "$GEN/avr"
    python3 -I "$HERE/tools/rewrite_header.py" "$DFP_HDR" \
        --out-header "$GEN/avr/io${MCUNAME}.h" \
        --out-asserts "$OUT/layout_asserts.c" \
        --report "$OUT/header-report.txt"
    $CC -std=gnu99 -fshort-enums -I "$GEN" -I "$HERE/include" \
        -c "$OUT/layout_asserts.c" -o "$OUT/layout_asserts.o"
    log "layout asserts: PASS ($(grep -c '^_Static_assert' "$OUT/layout_asserts.c") asserts)"
fi

HOSTINC=(-I "$HERE/include" -I "$GEN")

# ---------------------------------------------------------------- headers
if want headers; then
    log "host avr-libc stand-ins: each header alone with -fsyntax-only"
    for h in avr/io.h avr/sfr_defs.h avr/interrupt.h avr/sleep.h avr/wdt.h \
             avr/eeprom.h avr/pgmspace.h avr/power.h avr/xmega.h \
             util/delay_basic.h host_switch.h host_hooks.h; do
        printf '#include <%s>\n' "$h" \
          | $CC -std=gnu99 -fshort-enums -D__AVR_AVR32DD20__ "${HOSTINC[@]}" \
                -fsyntax-only -x c - \
          && printf '   ok  %s\n' "$h"
    done
fi

# Anduril flags from bin/build.sh, minus -mmcu, DFP -B/-I, -Os and -fwhole-program
# (kept as a recorded deviation, see FINDINGS.md)
INCLUDES=(-I "$SRC/.build" -I "$SRC/ui" -I "$SRC/hw" -I "$SRC")
MCUFLAGS=(-DMCUNAME=$MCUNAME -DMCU=0x32dd20 -DATTINY=32dd20 -D__AVR_AVR32DD20__)
MODEL_NUMBER="$(head -1 "$SRC/hw/hank/emisar-d3aa/model" 2>/dev/null | sed 'y/abcdefABCDEF/:;<=>?:;<=>?/' || true)"
OTHERFLAGS=(-DCFG_H=$TARGET "-DMODEL_NUMBER=\"$MODEL_NUMBER\"")
HOSTFLAGS=(-include host_switch.h -include host_hooks.h -Dmain=anduril_main)
CFLAGS=(-Wall -g -std=gnu99 -fgnu89-inline -fshort-enums "${MCUFLAGS[@]}" "${INCLUDES[@]}" "${HOSTINC[@]}")
EXTRA_CFLAGS=(${EXTRA_CFLAGS:-})

# ---------------------------------------------------------------- build
if want build; then
    log "preprocess ui/anduril/anduril.c -> out/anduril.i"
    $CC -E "${OTHERFLAGS[@]}" "${HOSTFLAGS[@]}" "${CFLAGS[@]}" \
        "$SRC/ui/anduril/anduril.c" -o "$OUT/anduril.i"
    log "compile ui/anduril/anduril.c -> out/anduril.o (Anduril flags, log: out/build.log)"
    set +e
    $CC -c "${OTHERFLAGS[@]}" "${HOSTFLAGS[@]}" "${CFLAGS[@]}" \
        "$SRC/ui/anduril/anduril.c" -o "$OUT/anduril.o" > "$OUT/build.log" 2>&1
    rc=$?
    set -e
    printf '   warnings: %s  errors: %s\n' "$(grep -c 'warning:' "$OUT/build.log")" "$(grep -c 'error:' "$OUT/build.log")"
    [ $rc -eq 0 ] || { grep -A5 'error:' "$OUT/build.log" | head -40; exit 1; }
    grep -o '\[-W[a-zA-Z0-9=-]*\]' "$OUT/build.log" | sort | uniq -c | sort -rn > "$OUT/warning-classes.txt" || true
    cat "$OUT/warning-classes.txt"
    # diagnostic pass for host-vs-AVR width issues (not part of the Anduril flags)
    log "diagnostic pass: -Wextra -Wconversion -Wpointer-to-int-cast ... (log: out/build-wide.log)"
    $CC -fsyntax-only "${OTHERFLAGS[@]}" "${HOSTFLAGS[@]}" "${CFLAGS[@]}" \
        -Wextra -Wconversion -Wpointer-to-int-cast -Wint-to-pointer-cast -Wcast-align=strict \
        -Wshift-overflow=2 -Wstrict-overflow=2 \
        "$SRC/ui/anduril/anduril.c" > "$OUT/build-wide.log" 2>&1 || true
    grep -o '\[-W[a-zA-Z0-9=-]*\]' "$OUT/build-wide.log" | sort | uniq -c | sort -rn > "$OUT/warning-classes-wide.txt" || true
    cat "$OUT/warning-classes-wide.txt"
fi

# ---------------------------------------------------------------- link
if want link; then
    log "link anduril.o against the stub harness -> out/stub-link"
    $CC -g "${HOSTINC[@]}" -c "$HERE/harness/stub.c" -o "$OUT/stub.o"
    $CC -g -o "$OUT/stub-link" "$OUT/anduril.o" "$OUT/stub.o"
    nm "$OUT/stub-link" | grep -E ' T __vector_[0-9]+$' | tee "$OUT/vectors.txt"
fi

# ---------------------------------------------------------------- harness
SAN=(-fsanitize=address,undefined -fno-sanitize-recover=all -fno-omit-frame-pointer)
if want harness; then
    log "harness unit check (time model, D3)"
    $CC -g -O1 -Wall "${HOSTINC[@]}" "${SAN[@]}" -DHARNESS_UNIT_CHECK \
        "$HERE/harness/harness.c" "$HERE/harness/unit_time.c" -o "$OUT/unit-time"
    "$OUT/unit-time"

    log "build firmware + harness under ASan/UBSan -> out/d3aa"
    $CC -c "${OTHERFLAGS[@]}" "${HOSTFLAGS[@]}" "${CFLAGS[@]}" "${SAN[@]}" ${EXTRA_CFLAGS[@]+"${EXTRA_CFLAGS[@]}"} \
        "$SRC/ui/anduril/anduril.c" -o "$OUT/anduril-san.o"
    $CC -g -O1 -Wall "${HOSTINC[@]}" "${SAN[@]}" -c "$HERE/harness/harness.c" -o "$OUT/harness.o"
    $CC -g -O1 -Wall "${HOSTINC[@]}" "${SAN[@]}" -c "$HERE/harness/scenario_d3aa.c" -o "$OUT/scenario_d3aa.o"
    $CC "${SAN[@]}" -o "$OUT/d3aa" "$OUT/anduril-san.o" "$OUT/harness.o" "$OUT/scenario_d3aa.o"
fi

# ---------------------------------------------------------------- scenario
if want scenario; then
    log "run D7 scenario -> out/d3aa-trace.txt"
    export ANDURIL_COMMIT="$COMMIT"
    set +e
    "$OUT/d3aa" > "$OUT/d3aa-trace.txt" 2> "$OUT/d3aa-stderr.txt"
    rc=$?
    set -e
    grep '^# check\|^# scenario' "$OUT/d3aa-trace.txt" || true
    if [ $rc -ne 0 ] || [ -s "$OUT/d3aa-stderr.txt" ]; then
        log "scenario FAILED (exit $rc); stderr:"; cat "$OUT/d3aa-stderr.txt"; exit 1
    fi
    log "scenario PASS, no sanitizer report ($(wc -l < "$OUT/d3aa-trace.txt") trace lines)"
    # hang detection (task 4.2): no ADC result -> HOST_SPIN keeps jumping to PIT
    # ticks without a main-loop pass -> 10 s sim-time no-progress timeout (exit 4)
    set +e
    HOST_NO_ADC=1 "$OUT/d3aa" > "$OUT/d3aa-trace-no-adc.txt" 2>&1; rc=$?
    set -e
    log "no-ADC hang check: exit $rc (want 4) - $(grep -h 'FATAL' "$OUT/d3aa-trace-no-adc.txt" | head -1)"
    [ $rc -eq 4 ] || exit 1
    # early click (before the first standby): thermal finding, expected to fail check 1
    HOST_PRESS1_MS=3000 HOST_DEBUG=1 "$OUT/d3aa" > "$OUT/d3aa-trace-early-click.txt" 2>&1 || true
    log "early-click run: $(grep -c 'check FAIL' "$OUT/d3aa-trace-early-click.txt") failed checks (see FINDINGS.md)"
    for n in 1 16; do
        HOST_PASSES_PER_EVENT=$n "$OUT/d3aa" --no-header > "$OUT/d3aa-trace-passes$n.txt"
    done
    if cmp -s "$OUT/d3aa-trace-passes1.txt" "$OUT/d3aa-trace-passes16.txt"; then
        log "passes-per-event 1 vs 16: traces identical"
    else
        log "passes-per-event 1 vs 16: traces DIFFER (diff -u out/d3aa-trace-passes{1,16}.txt)"
    fi
fi

log "done (Anduril $COMMIT)"
