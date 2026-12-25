#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Rebuild the spike: build.sh WORKDIR
# Needs docker and the image anduril-build:latest (avr-gcc 14.3, avr-libc).
# Result in WORKDIR: simavr-bus, d4k.{elf,bin,nm}, d4k-int16.{elf,bin,nm}
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"; W="$(mkdir -p "$1" && cd "$1" && pwd)"; cd "$W"
SIMAVR=56ceb63; FW=36277887f4e8a6567c9f4be3e45873a57225b1e3; FORK="${ANDURIL_DIR:-$HOME/anduril-fork}"
[ -d simavr ] || git clone -q https://github.com/buserror/simavr.git simavr
git -C simavr checkout -q -f "$SIMAVR"
[ -n "${PLAIN:-}" ] || git -C simavr apply "$HERE/simavr-phase-pwm.patch"
rm -rf fw fw-int16; mkdir fw; git -C "$FORK" archive "$FW" | tar -x -C fw
cp -r fw fw-int16; patch -s -d fw-int16 -p1 < "$HERE/int16-canary.patch"
cp "$HERE/simavr-bus.c" .
docker build -q -t anduril-simavr-spike:tmp - >/dev/null <<'D'
FROM anduril-build:latest
RUN apt-get update -qq && apt-get install -y -qq --no-install-recommends gcc make libc6-dev libelf-dev pkg-config python3 git >/dev/null
D
docker run --rm --network none -u "$(id -u):$(id -g)" -e HOME=/tmp -v "$W:$W" -w "$W" anduril-simavr-spike:tmp sh -euc '
make -C simavr/simavr -j6 RELEASE=1 all >simavr.log 2>&1
for v in "fw d4k" "fw-int16 d4k-int16"; do set -- $v
  (cd $1 && ./make emisar-d4k-3ch >build.log 2>&1); cp $1/ui/anduril/anduril.elf $2.elf
  avr-objcopy -O binary -R .eeprom -R .fuse $2.elf $2.bin
  avr-nm -n $2.elf | grep -E "^[0-9a-f]{8} [tTbBdD] [a-zA-Z_]" >$2.nm
done
SV=simavr/simavr; H=fw/arch/host/runtime
# libelf stays unresolved: only the ELF loader uses it, the backend loads a raw image
gcc -O2 -Wall -Wextra -Wno-unused-parameter -static -I$H -I$SV/sim -I$SV/cores -o simavr-bus simavr-bus.c \
  $H/simbus_codec.c $SV/obj-x86_64-linux-gnu/libsimavr.a -lm -lpthread -Wl,--unresolved-symbols=ignore-all'
ls -l simavr-bus d4k.bin d4k-int16.bin
