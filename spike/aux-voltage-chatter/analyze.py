#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-or-later
"""Spike: decode the D3AA aux RGB colour from a trace and count colour changes.

D3AA passive aux (arch/avr32dd20.c mcu_set_auxrgb_power): R = PA3, G = PA2,
B = PA0; per pin DIR=1,OUT=0 off, DIR=0 (+pull-up) low, DIR=1,OUT=1 high.
A frame is the state after the last change at one time stamp. The shown
colour is the set of lit channels (off frames of the blink are skipped).

  analyze.py TRACE [--from-ms T] [--window-ms W] [--events]
Prints JSON: colour changes, max changes per window, colour histogram.
"""
import argparse
import json
from collections import Counter

PINS = {"R": 3, "G": 2, "B": 0}
NAMES = {"": "black", "R": "red", "RG": "yellow", "G": "green", "GB": "cyan",
         "B": "blue", "RB": "purple", "RGB": "white"}


def frames(path):
    st = {"reg.porta_dir": 0, "reg.porta_out": 0}
    vbat = None
    last_t = None
    with open(path) as f:
        for line in f:
            o = json.loads(line)
            if "ch" not in o:
                continue
            t = o["t"]
            if last_t is not None and t != last_t:
                yield last_t, dict(st), vbat
            last_t = t
            if o["ch"] in st:
                st[o["ch"]] = int(o["v"])
            elif o["ch"] == "vbat":
                vbat = o["v"]
    if last_t is not None:
        yield last_t, dict(st), vbat


def colour(st):
    lit = ""
    for c, pin in PINS.items():
        d = (st["reg.porta_dir"] >> pin) & 1
        o = (st["reg.porta_out"] >> pin) & 1
        if d == 0 or o == 1:
            lit += c
    return lit


def main():
    p = argparse.ArgumentParser()
    p.add_argument("trace")
    p.add_argument("--from-ms", type=float, default=10000)
    p.add_argument("--window-ms", type=float, default=60000)
    p.add_argument("--events", action="store_true")
    a = p.parse_args()

    # trace t is in µs of sim time; shown = lit frames (t_ms, colour, vbat)
    shown = [(t / 1000, colour(st), vbat) for t, st, vbat in frames(a.trace)]
    shown = [(t, c, v) for t, c, v in shown if t >= a.from_ms and c]

    changes = []
    prev = None
    for t, c, v in shown:
        if prev is not None and c != prev:
            changes.append((t, NAMES.get(prev, prev), NAMES.get(c, c), v))
        prev = c
    worst = 0
    for i, ch in enumerate(changes):
        n = sum(1 for later in changes[i:] if later[0] < ch[0] + a.window_ms)
        worst = max(worst, n)
    res = {
        "trace": a.trace,
        "lit_frames": len(shown),
        "changes": len(changes),
        "max_changes_per_window": worst,
        "window_ms": a.window_ms,
        "colours": dict(Counter(NAMES.get(c, c) for _, c, _ in shown)),
    }
    if a.events:
        res["change_events"] = [{"t_ms": round(t, 1), "from": f, "to": to, "vbat": v} for t, f, to, v in changes]
    print(json.dumps(res, indent=1))


if __name__ == "__main__":
    main()
