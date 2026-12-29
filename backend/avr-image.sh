# SPDX-License-Identifier: GPL-3.0-or-later
# Build the AVR image of a target; sourced by backend/*/build.sh.
#
# avr_image TARGET HERE MCU F_CPU [EXTRA [PACK]]
#   TARGET  an Anduril target, or test/NAME for the program HERE/test/NAME.c
#   EXTRA   more shell commands to run with the AVR toolchain
#   PACK    directory of the device pack in arch/dfp (default MCU)
# Reads $SRC (the exported Anduril tree, $OUT/src) and $OUT; the caller
# defines die(). Leaves avr.elf, avr.bin (flash), avr.nm and avr-gcc.version
# in $OUT. avr-gcc comes from PATH, else from the docker image AVR_IMAGE
# (default anduril-build:latest).
AVR_IMAGE="${AVR_IMAGE:-anduril-build:latest}"

# an EXTRA for avr_image: copies avr-libc's register headers of the attiny1634
# and the attiny85 to $OUT/avr (the other chips have theirs in a device pack)
HEADERS_CLASSIC='mkdir -p avr; for n in 1634 85; do
echo "#include <avr/io.h>" | avr-gcc -mmcu=attiny$n -M -E - | tr " \\\\" "\n\n" | grep "/iotn[0-9x]*.h$" | xargs -I{} cp {} avr/
done'

# runs a shell script in $OUT, which is all it can see in docker
avr() {
    if command -v avr-gcc >/dev/null; then
        # the export has no .git: keep git from finding the repo around it
        (cd "$OUT" && GIT_CEILING_DIRECTORIES="$OUT" sh -euc "$1")
    else
        command -v docker >/dev/null || die "no avr-gcc in PATH and no docker (install gcc-avr and avr-libc, or set AVR_IMAGE)"
        docker image inspect "$AVR_IMAGE" >/dev/null 2>&1 \
            || die "no avr-gcc in PATH and no docker image $AVR_IMAGE (install gcc-avr and avr-libc, or set AVR_IMAGE)"
        docker run --rm --network none -u "$(id -u):$(id -g)" -e HOME=/tmp -v "$OUT:$OUT" -w "$OUT" "$AVR_IMAGE" sh -euc "$1"
    fi
}

# test_board TARGET HERE BOARD: the light whose wiring TARGET has. A test program
# names one with "board: LIGHT" in its comment, else it is BOARD.
test_board() {
    local b=""
    [ "${1#test/}" = "$1" ] || b="$(sed -n 's/.*board: \([^ ]*\).*/\1/p' "$2/test/${1#test/}.c" 2>/dev/null | head -1)"
    echo "${b:-$3}"
}

avr_image() {
    local target="$1" here="$2" mcu="$3" f_cpu="$4" extra="${5:-}" t pack dfp=""
    local extract="avr-objcopy -O binary -R .eeprom -R .fuse avr.elf avr.bin
avr-nm avr.elf > avr.nm
avr-gcc -dumpfullversion > avr-gcc.version
$extra"
    if [ "${target#test/}" != "$target" ]; then
        t="$here/test/${target#test/}.c"
        [ -f "$t" ] || die "no test program $t"
        cp "$t" "$OUT/test.c"
        [ ! -f "$here/test/test.h" ] || cp "$here/test/test.h" "$OUT/"
        # the device pack, where the toolchain needs one (as bin/build.sh of Anduril)
        pack="src/arch/dfp/${6:-$mcu}"
        [ ! -d "$OUT/$pack/gcc" ] || dfp="-B $pack/gcc/dev/$mcu/ -I $pack/include/"
        avr "avr-gcc -mmcu=$mcu $dfp -DF_CPU=${f_cpu}UL -Os -Wall -std=gnu99 -o avr.elf test.c
$extract" > "$OUT/avr-build.log" 2>&1 || { tail -20 "$OUT/avr-build.log" >&2; die "AVR build of $target failed"; }
    else
        # by the path of its anduril.h: ./make NAME builds every light whose
        # name contains NAME, and the last one would stay in anduril.elf
        [ -f "$OUT/src/hw/$target/anduril.h" ] || die "no target $target (no hw/$target/anduril.h)"
        avr "(cd src && ./make hw/$target/anduril.h)
cp src/ui/anduril/anduril.elf avr.elf
$extract" > "$OUT/avr-build.log" 2>&1 || { tail -20 "$OUT/avr-build.log" >&2; die "AVR build of $target failed"; }
    fi
    [ -s "$OUT/avr.bin" ] || die "the AVR build of $target left no image (log: $OUT/avr-build.log)"
    # avr-gcc names the chip in a note of the ELF file
    grep -aq "deviceinfo" "$OUT/avr.elf" && grep -aqw "$mcu" "$OUT/avr.elf" \
        || die "the AVR build of $target gave an image for another chip than $mcu (log: $OUT/avr-build.log)"
    if [ "$extra" = "$HEADERS_CLASSIC" ]; then
        for t in avr/iotn1634.h avr/iotn85.h avr/iotnx5.h; do [ -s "$OUT/$t" ] || die "the AVR toolchain has no $t (log: $OUT/avr-build.log)"; done
    fi
}
