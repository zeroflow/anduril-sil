# SPDX-License-Identifier: GPL-3.0-or-later
"""compare.py HOST.ndjson YAS.ndjson [-v CHANNEL]: value sequences per output channel, short states (<200 us) dropped."""
import json, sys
def load(p):
    c = {}
    for l in open(p):
        o = json.loads(l)
        n = o.get("ch") or o.get("name")
        if o.get("k") == "out": c.setdefault(n, []).append((o["t"], o.get("v")))
    r = {}
    for n, s in c.items():
        q = [x for i, x in enumerate(s) if i + 1 == len(s) or s[i + 1][0] - x[0] >= 200]
        r[n] = [x for i, x in enumerate(q) if not i or x[1] != q[i - 1][1]]
    return r
a, b = load(sys.argv[1]), load(sys.argv[2])
show = sys.argv[4] if len(sys.argv) > 3 else None
if show:
    for x in (a, b): print([(t / 1e6, v) for t, v in x.get(show, [])][:60])
    sys.exit()
for n in sorted(set(a) | set(b)):
    x, y = a.get(n, []), b.get(n, [])
    same = [v for _, v in x] == [v for _, v in y]
    dt = max((abs(p[0] - q[0]) for p, q in zip(x, y)), default=0) / 1000
    k = next((i for i, (p, q) in enumerate(zip(x, y)) if p[1] != q[1]), min(len(x), len(y)))
    print(f"  {n:26s} {'same' if same else 'DIFF'} n={len(x)}/{len(y)}" + (f" max dt {dt:.1f} ms" if same else f" first at {k}: {x[k:k+2]} vs {y[k:k+2]}"))
