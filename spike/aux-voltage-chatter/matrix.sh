#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-3.0-or-later
# Spike: noise matrix around the green/cyan threshold, base vs fix.
# Usage: matrix.sh CENTER_V  (prints one line per run)
set -euo pipefail
cd "$(dirname "$0")"
C="${1:-3.659}"
mkdir -p out/sc out/tr
printf '%-6s %-6s %-6s %-4s  %-5s %-5s  %s\n' sigma period seed fw chg max60 colours
for sigma in 2 5 10 20; do
  for period in 100 1000; do
    for seed in 1 2; do
      sc="out/sc/n-$C-$sigma-$period-$seed.json"
      python3 gen.py noise "$C" "$sigma" "$period" "$seed" --end-ms 190000 > "$sc"
      for fw in base fix; do
        tr="out/tr/n-$C-$sigma-$period-$seed-$fw.ndjson"
        ../../build/asil run -q --fw "out/$fw/anduril-host" --trace "$tr" "$sc" >/dev/null
        python3 analyze.py "$tr" --from-ms 70000 | python3 -c '
import json,sys; r=json.load(sys.stdin)
print("%-5d %-5d  %s" % (r["changes"], r["max_changes_per_window"], r["colours"]))' \
          | sed "s/^/$(printf '%-6s %-6s %-6s %-4s  ' "$sigma" "$period" "$seed" "$fw")/"
      done
    done
  done
done
