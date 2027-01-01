#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Builds the browser core: build/browser/site/ gets CHIP.mjs and CHIP.wasm for each chip, and data.json with the
# lights and cells; build/browser/replay.cjs runs the plant's check files.
#
# Usage: browser/build.sh [CHIP]...      (default: all four)
# Needs: Go, what bin/build-fw.sh needs, and Docker for the pinned Emscripten.
# Env:   EMSDK_IMAGE, another image; EMCC_JOBS, compilers at a time (default: the number of CPUs)
#
# For each chip one of its lights is built first: that gives the emulator with its patches, the device header and
# the fork's runtime files. All yasimavr and plant objects are shared by the chips.
set -euo pipefail
IMAGE="${EMSDK_IMAGE:-emscripten/emsdk:7.0.5@sha256:b65cf3fb6a6737d45401458342164e1e5a1f20b5917bc4dc6c445bae6a0f10c1}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"; cd "$ROOT"
B=build/browser
CHIPS=(attiny1634 attiny85 attiny1616 avr32dd20)
# CHIP: a light with it, and its device header, in the light's build
declare -A LIGHT=([attiny1634]=hank/emisar-d4v2 [attiny85]=hank/emisar-d4s [attiny1616]=fireflies/lume-x1/attiny1616@avr [avr32dd20]=hank/emisar-d3aa@avr)
declare -A HEADER=([attiny1634]=avr/iotn1634.h [attiny85]=avr/iotn85.h
    [attiny1616]=src/arch/dfp/attiny1616/include/avr/iotn1616.h [avr32dd20]=src/arch/dfp/avrdd/include/avr/ioavr32dd20.h)
light_dir() { echo "build/$SHA/${LIGHT[$1]}"; }
SHA="$(sed -n 's/^commit *= *//p' anduril.lock)"

# what both languages get. The plant must not get fused or fast arithmetic (exp.hpp checks it)
FLAGS=(-O3 -flto -fwasm-exceptions)
LINK=("${FLAGS[@]}" -sALLOW_MEMORY_GROWTH -sINITIAL_MEMORY=4MB)

inside() { # in the Emscripten container: CHIP...
    local first emu inc rt o="$B/obj" f name chip src
    first="$(light_dir "$1")" emu="$(readlink -f "$first/emulator")"
    inc="$emu/yasimavr-include" rt="$first/src/arch/host/runtime"
    mkdir -p "$o"; rm -f "$o"/*.o
    # compile OUT SOURCE FLAG...: in the background, JOBS at a time; a failure is found by its missing object
    compile() {
        local out="$1" src="$2"; shift 2
        while [ "$(jobs -rp | wc -l)" -ge "$JOBS" ]; do wait -n || true; done
        case "$src" in
            *.c) emcc -c "${FLAGS[@]}" -std=gnu11 -o "$out" "$src" "$@" & ;;
            *) em++ -c "${FLAGS[@]}" -std=c++20 -o "$out" "$src" "$@" & ;;
        esac
        WANT+=("$out")
    }
    WANT=()
    # yasimavr relies on headers that libstdc++ includes by itself and libc++ does not
    local yasimavr=(-w -Wno-c++11-narrowing -include cstdlib -include cstring -include algorithm -include array -Ibrowser/elf -I$B/gen -isystem "$inc" -isystem "$inc/core")
    for src in "$inc"/core/*.cpp "$inc"/ioctrl_common/*.cpp "$inc"/arch_*.cpp; do
        compile "$o/y_$(basename "$src" .cpp).o" "$src" "${yasimavr[@]}"
    done
    compile "$o/chips.o" backend/yasimavr/chips.cpp -Wall -Wextra -I"$rt"
    compile "$o/plant.o" internal/plant/plant.cpp -Wall -Wextra
    compile "$o/replay.o" internal/plant/testdata/replay.cpp -Wall -Wextra -Iinternal/plant
    for name in noise board; do compile "$o/$name.o" "$rt/$name.c" -I"$rt"; done
    for chip; do
        src="$(light_dir "$chip")"
        f="src/arch/host/mcu/${chip}_outputs.def"
        [ -f "$src/$f" ] && f="$src/$f" || f="backend/yasimavr/${chip}_outputs.def"
        compile "$o/outputs_$chip.chip.o" backend/yasimavr/outputs.c -I"$rt" -I"$src" -DDEVICE_HEADER="\"$ROOT/$src/${HEADER[$chip]}\"" -DOUTPUTS_DEF="\"$ROOT/$f\""
        compile "$o/core_$chip.chip.o" browser/core.cpp "${yasimavr[@]}" -I"$rt" -Ibackend/yasimavr -DMCU_NAME="\"$chip\"" -DCHIP_DESCRIPTION="\"$ROOT/$B/gen/$chip.cpp\""
    done
    wait
    for f in "${WANT[@]}"; do [ -f "$f" ] || { echo "browser/build.sh: $f was not compiled" >&2; exit 1; }; done
    local shared=("$o"/y_*.o "$o"/{chips,plant,noise,board}.o)
    for chip; do
        em++ "${LINK[@]}" -o "$B/site/$chip.mjs" "${shared[@]}" "$o/outputs_$chip.chip.o" "$o/core_$chip.chip.o" \
            -sMODULARIZE -sEXPORT_ES6 -sENVIRONMENT=web,worker,node -sFILESYSTEM=0 -sEXPORTED_FUNCTIONS=_malloc,_free \
            -sEXPORTED_RUNTIME_METHODS=HEAPU8,HEAPF64,HEAPU32,UTF8ToString,stringToUTF8,lengthBytesUTF8
    done
    em++ "${LINK[@]}" -o "$B/replay.cjs" "$o/replay.o" "$o/plant.o" -sENVIRONMENT=node -sNODERAWFS
}

if [ "${1:-}" = --inside ]; then shift; JOBS="$1"; shift; inside "$@"; exit; fi

[ $# -gt 0 ] && CHIPS=("$@")
for chip in "${CHIPS[@]}"; do
    [ -n "${LIGHT[$chip]:-}" ] || { echo "browser/build.sh: no chip $chip" >&2; exit 2; }
done
command -v docker >/dev/null || { echo "browser/build.sh: needs Docker for Emscripten ($IMAGE)" >&2; exit 1; }
mkdir -p $B/gen $B/site
for chip in "${CHIPS[@]}"; do
    bin/build-fw.sh "${LIGHT[$chip]%@avr}" --backend yasimavr | tail -1
    dir="$(light_dir "$chip")"
    "$dir/emulator/bin/python" -I browser/gen_chip.py "$chip" > "$B/gen/$chip.cpp"
done
(cd "$dir/emulator/yasimavr-include"
 for h in arch_*.h; do case "$h" in *_globals.h|*_utils.h) ;; *) echo "#include \"$h\"" ;; esac; done) > $B/gen/chip_headers.h
# yasimavr's own build writes this one; nothing here shows the version
printf '#define YASIMAVR_VERSION 0\n#define YASIMAVR_VERSION_STR "browser"\n' > $B/gen/sim_version.h
go run ./cmd/browserdata > $B/site/data.json
docker run --rm -u "$(id -u):$(id -g)" -v "$ROOT:$ROOT" -w "$ROOT" "$IMAGE" \
    bash browser/build.sh --inside "${EMCC_JOBS:-$(nproc)}" "${CHIPS[@]}"
for chip in "${CHIPS[@]}"; do
    printf '%s: %s bytes, %s with gzip\n' "$chip" "$(stat -c %s $B/site/$chip.wasm)" "$(gzip -9c $B/site/$chip.wasm | wc -c)"
done
