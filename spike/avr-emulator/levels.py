#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-or-later
"""levels.py TRACE...: ramp levels held for at least 100 ms during the last button hold."""
import json, sys
for p in sys.argv[1:]:
    ls = [json.loads(l) for l in open(p)]
    t0 = max(l["t"] for l in ls if l.get("ch") == "button" and l.get("v") == 1)
    ev = [(l["t"], l["v"]) for l in ls if l.get("ch") == "dbg.level"] + [(ls[-1]["t"], None)]
    out = [int(v) for (t, v), (n, _) in zip(ev, ev[1:]) if n > t0 and n - t >= 100_000 and v]
    st = [l["s"] for l in ls if l.get("ch") == "dbg.state"][-1]
    print(p.split("/")[-1], out, st)
