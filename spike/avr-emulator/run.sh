#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Run scenario files in parallel on the simavr backend: run.sh BACKEND FW_BASE OUTDIR SCENARIO.json...
set -u
BE=$1; export AVR_FW=$2; OUT=$3; shift 3; mkdir -p "$OUT"
one() { local n; n=$(basename "$1" .json); local s=$(date +%s%N)
  build/asil run "$1" --target hank/emisar-d4k-3ch --fw "$BE" --trace "$OUT/$n.ndjson" > "$OUT/$n.res" 2>&1; local rc=$?
  echo "$n exit $rc $(( ($(date +%s%N)-s)/1000000 )) ms $(wc -l < "$OUT/$n.ndjson") lines"; [ $rc = 0 ] || { cat "$OUT/$n.res" "$OUT/$n.ndjson.stderr" 2>/dev/null | head -5; }; }
for f in "$@"; do one "$f" & while [ "$(jobs -rp | wc -l)" -ge 6 ]; do wait -n; done; done; wait
