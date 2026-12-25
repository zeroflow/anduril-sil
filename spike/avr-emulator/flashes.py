#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-or-later
"""flashes.py TRACE...: how long battery check lasts and how often it blinks."""
import json, sys
for p in sys.argv[1:]:
    L = [json.loads(l) for l in open(p)]
    st = [(l["t"] / 1000, l["s"]) for l in L if l.get("ch") == "dbg.state"]
    b = [t for t, s in st if s == "battcheck_state"]
    if not b: print(p, "no battcheck"); continue
    e = [t for t, s in st if t > b[0] and s not in ("battcheck_state", "channel_mode_state", "unknown")] or [L[-1]["t"] / 1000]
    lv = [(l["t"] / 1000, l["v"]) for l in L if l.get("ch") == "dbg.level" and b[0] < l["t"] / 1000 <= e[0]]
    n = sum(1 for (t, v), (u, w) in zip(lv, lv[1:]) if v > 0 and w == 0 and u - t > 5)
    print(f"{'/'.join(p.split('/')[-2:])}: battery check {(e[0]-b[0])/1000:.2f} s, {n} flashes")
