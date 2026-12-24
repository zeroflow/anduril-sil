#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-or-later
"""Log a phone's light sensor through phyphox and compare it with the bench.

On the phone (Android): phyphox, experiment "Light", menu, "Allow remote
access". The phone shows an address such as http://PHONE:8080.

  bin/luxlog.py log http://PHONE:8080 out/turbo.csv --seconds 330
  bin/luxlog.py compare out/turbo.csv build/x4-turbo.ndjson
"""
import argparse
import bisect
import csv
import json
import os
import sys
import time
import urllib.error
import urllib.request

POINTS = (30, 60, 90, 120, 180, 240, 290)  # s into turbo


def get(base, path):
    with urllib.request.urlopen(f"{base}/{path}", timeout=5) as r:
        return json.load(r)


def control(base, cmd):
    if not get(base, f"control?cmd={cmd}").get("result"):
        sys.exit(f"phyphox refused '{cmd}'")


def save(path, rows):
    tmp = path + ".part"
    with open(tmp, "w", newline="") as f:
        w = csv.writer(f)
        w.writerow(["t_s", "lux"])
        w.writerows(rows)
    os.replace(tmp, path)


def fetch(base):
    b = get(base, "get?illum_time=full&illum=full")["buffer"]
    pairs = zip(b["illum_time"]["buffer"], b["illum"]["buffer"])
    return [(t, v) for t, v in pairs if t is not None and v is not None]


def log(a):
    base = a.url.rstrip("/")
    if os.path.exists(a.csv):
        sys.exit(f"{a.csv} exists; choose another name")
    try:
        names = {b["name"] for b in get(base, "config")["buffers"]}
    except (urllib.error.URLError, OSError) as e:
        sys.exit(f"no answer from {base}: {e}. Same network? Remote access on?")
    if not {"illum", "illum_time"} <= names:
        sys.exit("the open experiment is not phyphox's 'Light'")
    os.makedirs(os.path.dirname(a.csv) or ".", exist_ok=True)
    control(base, "clear")  # drops only the data of the open experiment
    control(base, "start")
    print(f"logging for {a.seconds:g} s to {a.csv}; Ctrl-C ends early")
    end, rows, bad = time.monotonic() + a.seconds, [], 0
    try:
        while time.monotonic() < end:
            time.sleep(min(2, max(0, end - time.monotonic())))
            try:
                rows, bad = fetch(base) or rows, 0
            except (urllib.error.URLError, OSError, ValueError) as e:
                bad += 1
                print(f"\nno data ({e}), retry {bad}")
                if bad == 15:
                    break
                continue
            if rows:
                save(a.csv, rows)
                print(f"\r{rows[-1][0]:6.1f} s  {rows[-1][1]:9.1f} lx  {len(rows)} values", end="", flush=True)
    except KeyboardInterrupt:
        pass
    try:
        control(base, "stop")
    except (urllib.error.URLError, OSError) as e:
        print(f"\ncould not stop phyphox: {e}")
    if not rows:
        sys.exit("\nno values received")
    print(f"\n{len(rows)} values in {a.csv}")


def held(rows, t):
    """The value at t; the sensor reports only changes, so it holds."""
    i = bisect.bisect_right([r[0] for r in rows], t) - 1
    return rows[max(i, 0)][1]


def curve(rows):
    """Start of turbo, and percent of the value at 30 s over the time since."""
    top = sorted(v for _, v in rows)[int(len(rows) * 0.98)]
    t0 = next(t for t, v in rows if v >= 0.85 * top)
    ref = held(rows, t0 + 30)
    pts = {p: 100 * held(rows, t0 + p) / ref for p in POINTS if t0 + p <= rows[-1][0] + 5}
    half = next((t - t0 for t, v in rows if t > t0 + 30 and v < ref / 2), None)
    return t0, pts, half


def compare(a):
    with open(a.csv, newline="") as f:
        real = [(float(r["t_s"]), float(r["lux"])) for r in csv.DictReader(f)]
    with open(a.trace) as f:
        ev = [json.loads(line) for line in f]
    bench = [(e["t"] / 1e6, e["v"]) for e in ev if e.get("ch") == "plant.lumens"]
    if not real or not bench:
        sys.exit("no lux values in the CSV or no plant.lumens in the trace")
    t0, r, rh = curve(real)
    _, b, bh = curve(bench)
    print(f"turbo starts at {t0:.1f} s of the log; 100 % is the value after 30 s")
    print("   s   real  bench   diff")
    for p in POINTS:
        if p in r:
            print(f"{p:4d} {r[p]:5.0f}% {b[p]:5.0f}% {r[p] - b[p]:+5.0f}")
    fmt = lambda h: "not reached" if h is None else f"{h:.0f} s"
    print(f"half brightness: real {fmt(rh)}, bench {fmt(bh)}")


p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
sub = p.add_subparsers(required=True)
q = sub.add_parser("log", help="start phyphox and save its lux values")
q.add_argument("url")
q.add_argument("csv")
q.add_argument("--seconds", type=float, default=330)
q.set_defaults(run=log)
q = sub.add_parser("compare", help="compare a turbo log with a bench trace")
q.add_argument("csv")
q.add_argument("trace")
q.set_defaults(run=compare)
a = p.parse_args()
a.run(a)
