#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Build the yasimavr backend for one target (called by bin/build-fw.sh).
#
# Usage: backend/yasimavr/build.sh TARGET --mcu MCU --src DIR --out DIR --commit SHA
#        backend/yasimavr/build.sh --test | --emulator | --key
#   TARGET  a target with this MCU, or test/NAME for backend/yasimavr/test/NAME.c
#           (attiny1634, attiny85: backend/MCU/test/NAME.c)
#   --mcu   attiny1616, avr32dd20, attiny1634 or attiny85; chips.cpp says how each is wired
#   --src   the exported Anduril tree (patched, if any)
#   --out   gets anduril-host, build-record.txt and the files they need
#   --test  build the emulator and run yasimavr's own tests on it
#   --emulator  only build the emulator, if it is not there yet
#   --key   print the name of the emulator build that this machine needs, and build nothing
#
# 1. The AVR image: Anduril's own ./make (backend/avr-image.sh).
# 2. yasimavr at the commit in yasimavr.lock with patches/*.patch, in a venv
#    under build/yasimavr/, built once per lock, patches, package list,
#    Python and compiler version and version of this script.
# 3. bus.cpp and chips.cpp with the fork's bus client, codec, noise generator and board
#    table as libbus.so, and the launcher anduril-host. yasimavr describes
#    its chips in Python, so the launcher starts the venv's Python with
#    launch.py, which builds the chip model and hands over to libbus.so.
# Env: AVR_IMAGE; YASIMAVR_DIR, a yasimavr checkout to take the commit from.
set -euo pipefail
die() { echo "build-yasimavr: $*" >&2; exit 1; }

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
CXX="${CXX:-g++}" CC="${CC:-gcc}"
# what differs between the chips here: the directory of the device pack (none
# for the classic chips, whose headers come with avr-libc), the light whose wiring
# a test program borrows, and the CPU clock it is built for
case "$TARGET:$MCU" in
    --test:*|--emulator:*|--key:*) ;;
    *:attiny1616) PACK=attiny1616 HDR=iotn1616.h TEST_BOARD=fireflies/lume-x1/attiny1616 TEST_CLOCK=10000000 ;;
    *:avr32dd20) PACK=avrdd HDR=ioavr32dd20.h TEST_BOARD=hank/emisar-d3aa TEST_CLOCK=12000000 ;;
    *:attiny85) PACK="" HDR=iotn85.h TEST_BOARD=hank/emisar-d4s TEST_CLOCK=8000000 ;;
    *:attiny1634) PACK="" HDR=iotn1634.h TEST_BOARD=hank/emisar-d4k-3ch TEST_CLOCK=8000000 ;;
    *) die "no chip ${MCU:-given (--mcu)} in this backend" ;;
esac

# ---- what the machine must have
command -v "$CXX" >/dev/null || die "no C++ compiler $CXX (Debian/Ubuntu: install g++)"
command -v "$CC" >/dev/null || die "no C compiler $CC (Debian/Ubuntu: install gcc)"
command -v python3 >/dev/null || die "no python3 (Debian/Ubuntu: install python3)"

# ---- yasimavr
lockval() { sed -n "s/^$1[[:space:]]*=[[:space:]]*//p" "$ROOT/yasimavr.lock" | tail -1; }
URL="$(lockval url)" YCOMMIT="$(lockval commit)"
[ -n "$URL" ] && [ -n "$YCOMMIT" ] || die "yasimavr.lock needs url and commit"
PATCHES=("$HERE"/patches/*.patch)
KEY="$({ cat "${PATCHES[@]}" "$HERE/requirements.txt" "$HERE/build.sh"; python3 -I -c 'import sys; print(sys.version)'
         "$CXX" --version; "$CC" --version; } | sha256sum | cut -c1-8)"
EMU="$ROOT/build/yasimavr/${YCOMMIT:0:12}-$KEY"
if [ "$TARGET" = --key ]; then echo "${EMU##*/}"; exit; fi
python3 -I -c 'import venv, ensurepip' 2>/dev/null || die "python3 cannot make a venv (Debian/Ubuntu: install python3-venv)"
echo '#include <Python.h>' | "$CC" -E $(python3 -I -c 'import sysconfig; print("-I" + sysconfig.get_path("include"))') - >/dev/null 2>&1 \
    || die "no Python headers (Debian/Ubuntu: install python3-dev)"
echo '#include <libelf.h>' | "$CXX" -E -x c++ - >/dev/null 2>&1 || die "no libelf.h (Debian/Ubuntu: install libelf-dev)"
if [ ! -f "$EMU/ok" ]; then
    mkdir -p "$ROOT/build/yasimavr"
    W="$(mktemp -d "$ROOT/build/yasimavr/tmp.XXXXXX")"; trap 'rm -rf "$W"' EXIT
    if [ -n "${YASIMAVR_DIR:-}" ]; then
        G="$YASIMAVR_DIR"
        git -C "$G" cat-file -e "$YCOMMIT^{commit}" 2>/dev/null || die "commit $YCOMMIT not in YASIMAVR_DIR=$G"
    else
        G="$ROOT/build/yasimavr/git"
        [ -d "$G" ] || git init -q --bare "$G"
        git -C "$G" cat-file -e "$YCOMMIT^{commit}" 2>/dev/null || git -C "$G" fetch -q --depth 1 "$URL" "$YCOMMIT" \
            || die "cannot fetch yasimavr commit $YCOMMIT from $URL"
    fi
    mkdir "$W/src"
    git -C "$G" archive "$YCOMMIT" | tar -x -C "$W/src"
    for p in "${PATCHES[@]}"; do
        patch -d "$W/src" -p1 --batch --forward --no-backup-if-mismatch -r - < "$p" > "$W/patch.log" 2>&1 \
            || { cat "$W/patch.log" >&2; die "yasimavr patch $(basename "$p") does not apply to yasimavr ${YCOMMIT:0:12}"; }
    done
    python3 -I -m venv "$W/emu" || die "cannot make a venv (Debian/Ubuntu: install python3-venv)"
    PIP=("$W/emu/bin/python" -I -m pip --disable-pip-version-check --no-cache-dir -q install)
    "${PIP[@]}" --only-binary :all: --require-hashes -r "$HERE/requirements.txt" \
        || die "cannot install the packages of backend/yasimavr/requirements.txt"
    # setuptools compiles one file after another. Compile the files of a library at the
    # same time; libraries and links keep their order.
    cat > "$W/setup.py" <<'EOF'
import concurrent.futures, os
import setuptools
from distutils.ccompiler import CCompiler

def compile(self, sources, output_dir=None, macros=None, include_dirs=None, debug=False,
            extra_preargs=None, extra_postargs=None, depends=None):
    macros, objects, extra_postargs, pp_opts, build = self._setup_compile(
        output_dir, macros, include_dirs, sources, depends, extra_postargs)
    cc_args = self._get_cc_args(pp_opts, debug, extra_preargs)
    with concurrent.futures.ThreadPoolExecutor(os.cpu_count()) as pool:
        jobs = [pool.submit(self._compile, obj, *build[obj], cc_args, extra_postargs, pp_opts)
                for obj in objects if obj in build]
        for job in jobs:
            job.result()
    return objects

CCompiler.compile = compile

EOF
    cat "$W/src/setup.py" >> "$W/setup.py"
    mv "$W/setup.py" "$W/src/setup.py"
    "${PIP[@]}" --no-index --no-deps --no-build-isolation "$W/src" > "$W/pip.log" 2>&1 \
        || { tail -40 "$W/pip.log" >&2; die "yasimavr does not compile"; }
    # for bus.cpp and --test; lib/yasimavr does not depend on the Python version
    mkdir "$W/emu/yasimavr-include"
    cp -r "$W"/src/lib_core/src/. "$W"/src/lib_arch_xt/src/. "$W"/src/lib_arch_avr/src/. "$W/emu/yasimavr-include/"
    cp -r "$W/src/tests" "$W/emu/yasimavr-tests"
    (cd "$W/emu/lib" && ln -s python3*/site-packages/yasimavr/lib yasimavr)
    touch "$W/emu/ok"
    mv -T "$W/emu" "$EMU" 2>/dev/null || [ -f "$EMU/ok" ] || die "cannot store $EMU"
fi
[ "$TARGET" != --emulator ] || exit 0

if [ "$TARGET" = --test ]; then
    # pytest goes to a directory of its own: the emulator stays as it is in use
    T="$(mktemp -d "$ROOT/build/yasimavr/test.XXXXXX")"; trap 'rm -rf "$T" ${W:+"$W"}' EXIT
    "$EMU/bin/python" -I -m pip --disable-pip-version-check --no-cache-dir -q install --only-binary :all: --require-hashes \
        --target "$T/pytest" -r "$HERE/requirements-test.txt" || die "cannot install pytest"
    cp -r "$EMU/yasimavr-tests" "$T/tests"
    cd "$T/tests"
    PYTHONPATH="$T/pytest" "$EMU/bin/python" -m pytest -q -p no:cacheprovider
    exit
fi

# ---- the board and the AVR image
BOARD="$TARGET"
[ "${TARGET#test/}" = "$TARGET" ] || BOARD="$TEST_BOARD"
. "$ROOT/backend/avr-image.sh"
HOST="$SRC/arch/host" OBJ="$OUT/obj" LINE=""
if [ -n "$PACK" ]; then
    grep -qE "^BOARD(_INTREF)?\(\"$BOARD\"," "$HOST/boards.def" \
        || die "target $TARGET has no line in the fork's arch/host/boards.def (battery sensing)"
    avr_image "$TARGET" "$HERE" "$MCU" "$TEST_CLOCK" "" "$PACK"
    HDR="$SRC/arch/dfp/$PACK/include/avr/$HDR" DEF="$HOST/mcu/${MCU}_outputs.def"
else
    BOARD="$(test_board "$TARGET" "$ROOT/backend/$MCU" "$BOARD")"
    LINE="$(awk -v t="$BOARD" '$1 == t { $1 = ""; print substr($0, 2) }' "$ROOT/backend/boards.def")"
    [ -n "$LINE" ] || die "target $TARGET has no line in backend/boards.def"
    avr_image "$TARGET" "$ROOT/backend/$MCU" "$MCU" "$TEST_CLOCK" "$HEADERS_CLASSIC"
    HDR="$OUT/avr/$HDR" DEF="$HERE/${MCU}_outputs.def"
fi

# ---- the executable: a launcher, and the files it loads from its directory
mkdir -p "$OBJ"
ln -sfnr "$EMU" "$OUT/emulator"
cp "$HERE/launch.py" "$OUT/launch.py"
for f in bus simbus_codec noise board; do
    "$CC" -c -O2 -g -Wall -Wextra -std=gnu11 -fPIC -DHOST_TARGET="\"$TARGET\"" -DHOST_COMMIT="\"$COMMIT\"" \
        -o "$OBJ/$f.o" "$HOST/runtime/$f.c"
done > "$OUT/link.log" 2>&1 \
    && "$CC" -c -O2 -g -Wall -Wextra -std=gnu11 -fPIC -I"$OUT" -DDEVICE_HEADER="\"$HDR\"" \
        -DOUTPUTS_DEF="\"$DEF\"" -o "$OBJ/outputs.o" "$HERE/outputs.c" >> "$OUT/link.log" 2>&1 \
    || { tail -30 "$OUT/link.log" >&2; die "the bus client does not compile (log: $OUT/link.log)"; }
"$CXX" -shared -O2 -g -Wall -Wextra -Wno-unused-parameter -std=c++20 -fPIC -DBOARD_NAME="\"$BOARD\"" -DBOARD_LINE="\"$LINE\"" -DMCU_NAME="\"$MCU\"" -DHOST_TARGET="\"$TARGET\"" \
    -I"$HOST/runtime" -isystem "$EMU/yasimavr-include" -o "$OUT/libbus.so" "$HERE/bus.cpp" "$HERE/chips.cpp" "$OBJ"/*.o \
    -L"$EMU/lib/yasimavr" -lyasimavr_core -lyasimavr_arch_xt -lyasimavr_arch_avr -Wl,-rpath,'$ORIGIN/emulator/lib/yasimavr' >> "$OUT/link.log" 2>&1 \
    || { tail -30 "$OUT/link.log" >&2; die "the backend does not compile (log: $OUT/link.log)"; }
cat > "$OUT/anduril-host" <<'EOF'
#!/bin/sh
# Starts the AVR image next to this file in yasimavr (backend/yasimavr/build.sh).
here="$(cd "$(dirname "$0")" && pwd)" || exit 1
for f in emulator/ok emulator/bin/python launch.py libbus.so avr.elf avr.nm; do
    [ -e "$here/$f" ] || { echo "anduril-host: missing file $here/$f (build the target again)" >&2; exit 1; }
done
exec "$here/emulator/bin/python" -I "$here/launch.py" "$@"
EOF
chmod +x "$OUT/anduril-host"
{
    printf 'target %s\nmcu %s\ncommit %s\nbackend yasimavr\nyasimavr %s\n' "$TARGET" "$MCU" "$COMMIT" "$YCOMMIT"
    for p in "${PATCHES[@]}"; do printf 'yasimavr-patch %s sha256:%s\n' "$(basename "$p")" "$(sha256sum < "$p" | cut -d' ' -f1)"; done
    printf 'avr-gcc %s\nimage sha256:%s\nbinary %s\n' "$(cat "$OUT/avr-gcc.version")" "$(sha256sum < "$OUT/avr.bin" | cut -d' ' -f1)" "$OUT/anduril-host"
} > "$OUT/build-record.txt"
