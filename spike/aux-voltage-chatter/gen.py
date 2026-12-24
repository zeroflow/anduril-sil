#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-or-later
"""Spike: write a D3AA scenario that enters lockout (4C) and then drives vbat.

Lockout's factory aux mode on Hank lights is blinking + voltage colour
(hw/hank/anduril.h), so the colour comes from voltage_to_rgb().

  gen.py const  V           constant vbat V
  gen.py sweep  V0 V1 STEP_MS  linear sweep from V0 to V1 in 1 mV steps
  gen.py noise  V SIGMA_MV PERIOD_MS SEED   vbat = V + gaussian noise, new value every PERIOD_MS
Common: --end-ms (default 130000), --lock-ms (time of the 4C, default 3000)
"""
import argparse
import json
import random
import sys


def clicks(t0, n, press=60, gap=120):
    ev = []
    t = t0
    for _ in range(n):
        ev += [{"t_ms": t, "ch": "button", "v": 1}, {"t_ms": t + press, "ch": "button", "v": 0}]
        t += press + gap
    return ev, t


def main():
    p = argparse.ArgumentParser()
    p.add_argument("mode", choices=["const", "sweep", "noise"])
    p.add_argument("args", nargs="*", type=float)
    p.add_argument("--end-ms", type=int, default=130000)
    p.add_argument("--lock-ms", type=int, default=3000)
    p.add_argument("--start-ms", type=int, default=10000, help="vbat drive starts here")
    a = p.parse_args()

    v0 = a.args[0]
    events, _ = clicks(a.lock_ms, 4)
    if a.mode == "sweep":
        v1, step_ms = a.args[1], int(a.args[2])
        n = round(abs(v1 - v0) * 1000)
        sgn = 1 if v1 > v0 else -1
        for i in range(1, n + 1):
            t = a.start_ms + i * step_ms
            if t >= a.end_ms:
                break
            events.append({"t_ms": t, "ch": "vbat", "v": round(v0 + sgn * i / 1000, 4)})
    elif a.mode == "noise":
        sigma, period, seed = a.args[1] / 1000, int(a.args[2]), int(a.args[3])
        rng = random.Random(seed)
        t = a.start_ms
        while t < a.end_ms:
            events.append({"t_ms": t, "ch": "vbat", "v": round(v0 + rng.gauss(0, sigma), 4)})
            t += period
    events.sort(key=lambda e: e["t_ms"])
    sc = {
        "initial": [{"ch": "vbat", "v": v0}, {"ch": "temp", "v": 25}, {"ch": "button", "v": 0}],
        "events": events,
        "end_ms": a.end_ms,
    }
    json.dump(sc, sys.stdout)
    print()


if __name__ == "__main__":
    main()
