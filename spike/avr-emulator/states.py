#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-or-later
"""states.py HOST_TRACE AVR_TRACE: UI state sequence after 1 s and the time offsets."""
import json, sys
def seq(p):
    return [(l["t"] / 1000, l["s"]) for l in map(json.loads, open(p)) if l.get("ch") == "dbg.state" and l["t"] > 1e6]
a, b = map(seq, sys.argv[1:3])
same = [s for _, s in a] == [s for _, s in b]
name = sys.argv[1].split("/")[-1]
print(f"{name}: {'same' if same else 'DIFFERENT'} {len(a)} states", end="")
if same: print(f", largest offset {max([abs(x[0]-y[0]) for x, y in zip(a, b)] or [0]):.1f} ms")
else: print("\n  host", a[:12], "\n  avr ", b[:12])
