#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-or-later
"""Log a light sensor and compare the recording with the bench.

Two sources, told apart by their answer:
- phyphox on an Android phone: experiment "Light", menu, "Allow remote
  access". The phone shows an address such as http://PHONE:8080.
- the ESPHome light meter of docs/hardware-checks/luxmeter.yaml, at
  http://ADDRESS.

  bin/luxlog.py log http://PHONE:8080 out/x4.csv
  bin/luxlog.py compare out/x4.csv build/x4-check.ndjson
"""
import argparse
import bisect
import csv
import json
import os
import statistics
import sys
import time
import urllib.error
import urllib.request

POINTS = (30, 60, 90, 120, 180, 240, 300, 360)  # s into turbo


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
        w.writerow(["t_s", "lux"] if len(rows[0]) == 2 else ["t_s", "volt", "head_c", "ambient_c"])
        w.writerows(rows)
    os.replace(tmp, path)


def fetch(base):
    b = get(base, "get?illum_time=full&illum=full")["buffer"]
    pairs = zip(b["illum_time"]["buffer"], b["illum"]["buffer"])
    return [(t, v) for t, v in pairs if t is not None and v is not None]


def states(base):
    """The (name, value) pairs of ESPHome's event stream; ends on an error."""
    with urllib.request.urlopen(f"{base}/events", timeout=15) as r:
        for line in r:
            if not line.startswith(b"data: {"):
                continue
            try:
                d = json.loads(line[6:])
            except ValueError:
                continue
            if str(d.get("id", "")).startswith("sensor/"):
                yield d["id"].split("/")[-1].lower(), d.get("value")


def log_esphome(a, base):
    print(f"ESPHome light meter: logging to {a.csv} until turbo levels out, at most {a.seconds:g} s")
    begin, rows, temp, bad, shown, warned = time.monotonic(), [], {}, 0, 0, False
    now = lambda: time.monotonic() - begin
    done = False
    try:
        while not done and now() < a.seconds and bad < 15:
            try:
                for name, v in states(base):
                    if name in ("head", "ambient"):
                        temp[name] = v
                    if name != "light" or not isinstance(v, (int, float)):
                        continue
                    bad = 0
                    rows.append((round(now(), 3), v, temp.get("head"), temp.get("ambient")))
                    if v > 1.95 and not warned:
                        warned = True
                        print("\nnear the sensor's limit: more distance")
                    if now() - shown >= 2:
                        shown = now()
                        save(a.csv, rows)
                        print(f"\r{shown:6.1f} s  {v:8.4f} V  head {temp.get('head')} C  {len(rows)} values", end="", flush=True)
                        if levelled(rows, shown):
                            print("\nturbo has levelled out")
                            done = True
                    if done or now() >= a.seconds:
                        break
                else:
                    raise OSError("stream ended")
            except (urllib.error.URLError, OSError) as e:
                bad += 1
                print(f"\nno data ({e}), retry {bad}")
                time.sleep(2)
    except KeyboardInterrupt:
        pass
    if not rows:
        sys.exit("\nno values received")
    save(a.csv, rows)
    print(f"\n{len(rows)} values in {a.csv}")


def is_esphome(base):
    try:
        with urllib.request.urlopen(f"{base}/events", timeout=5) as r:
            return r.headers.get_content_type() == "text/event-stream"
    except (urllib.error.URLError, OSError):
        return False


def log(a):
    base = a.url.rstrip("/")
    if os.path.exists(a.csv):
        sys.exit(f"{a.csv} exists; choose another name")
    if is_esphome(base):
        os.makedirs(os.path.dirname(a.csv) or ".", exist_ok=True)
        return log_esphome(a, base)
    try:
        names = {b["name"] for b in get(base, "config")["buffers"]}
    except (urllib.error.URLError, OSError) as e:
        sys.exit(f"no answer from {base}: {e}. Same network? Remote access on?")
    if not {"illum", "illum_time"} <= names:
        sys.exit("the open experiment is not phyphox's 'Light'")
    os.makedirs(os.path.dirname(a.csv) or ".", exist_ok=True)
    control(base, "clear")  # drops only the data of the open experiment
    control(base, "start")
    print(f"logging to {a.csv} until turbo levels out, at most {a.seconds:g} s")
    begin, rows, bad = time.monotonic(), [], 0
    end = begin + a.seconds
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
                if levelled(rows, time.monotonic() - begin):
                    print("\nturbo has levelled out")
                    break
    except KeyboardInterrupt:
        pass
    try:
        control(base, "stop")
    except (urllib.error.URLError, OSError) as e:
        print(f"\ncould not stop phyphox: {e}")
    if not rows:
        sys.exit("\nno values received")
    # the sensor is silent while nothing changes: close the last value
    rows.append((max(rows[-1][0], time.monotonic() - begin), rows[-1][1]))
    save(a.csv, rows)
    print(f"\n{len(rows)} values in {a.csv}")


def grid(rows, end=None, dt=0.25):
    """Values every dt s. The sensor reports only changes, so each one holds."""
    ts, out, t = [r[0] for r in rows], [], rows[0][0]
    while t <= (end or rows[-1][0]):
        out.append((t, rows[bisect.bisect_right(ts, t) - 1][1]))
        t += dt
    return out


def held(rows, t):
    """The value at t."""
    return rows[max(bisect.bisect_right([r[0] for r in rows], t) - 1, 0)][1]


def peak(g):
    """The highest value held for 3 s."""
    return max((min(v for _, v in g[i:i + 12]) for i in range(len(g) - 11)), default=0)


def levelled(rows, now):
    """Below 60 % of turbo, and less than 3 % change within 60 s."""
    g = grid(rows, now)
    if now < 180:
        return False
    old = statistics.median(v for t, v in g if now - 90 < t <= now - 60)
    new = statistics.median(v for t, v in g if t > now - 30)
    top = peak(g)
    steady = all(0.85 * new < v < 1.15 * new for t, v in g if t > now - 90)
    return 0.05 * top < new < 0.6 * top and abs(new - old) < 0.03 * new and steady


def steps(g, floor):
    """Brightness of each distinct step, brightest first, with its count."""
    found, i = [], 0
    while i + 6 <= len(g):
        j = i + 6  # 1.5 s
        if max(v for _, v in g[i:j]) > 1.15 * min(v for _, v in g[i:j]) or g[i][1] < floor:
            i += 1
            continue
        mid = statistics.median(v for _, v in g[i:j])
        while j < len(g) and mid / 1.15 < g[j][1] < mid * 1.15:
            j += 1
        found.append(statistics.median(v for _, v in g[i:j]))
        i = j
    groups = []
    for v in sorted(found, reverse=True):
        if groups and groups[-1][-1] < 1.25 * v:
            groups[-1].append(v)
        else:
            groups.append([v])
    return [(statistics.median(x), len(x)) for x in groups]


def analyse(rows):
    """Start of turbo, steps before it and the curve after it, in percent."""
    dark = statistics.median(v for _, v in grid(rows)[:8])  # light still off
    g = [(t, max(v - dark, 0)) for t, v in grid(rows)]
    top = peak(g)
    if top <= 0:
        sys.exit("no light in the recording")
    # The highest step stays below 85 %. Turbo may have been tried briefly
    # before: the last climb counts for the curve, the first ends the steps.
    first = next(t for t, v in g if v >= 0.85 * top)
    t0, low = first, False
    for t, v in g:
        if v < 0.02 * top:
            low = True
        elif low and v >= 0.85 * top:
            t0, low = t, False
    after = [(t - t0, v) for t, v in g if t >= t0]
    off = next((t for t, v in after if v < 0.02 * top), None)  # light off
    if off is not None:
        after = [(t, v) for t, v in after if t < off]
    at = lambda s: next((v for t, v in after if t >= s), None)
    if not at(30):
        sys.exit("less than 30 s of turbo in the recording")
    ref = top  # the start of turbo: the real light fades from there
    lv = steps([x for x in g if x[0] < first - 0.5], max(0.0015 * top, 0.5 * dark))
    pts = {p: 100 * at(p) / ref for p in POINTS if at(p) is not None}
    half = next((t for t, v in after if t > 30 and v < ref / 2), None)
    return t0, [(100 * v / ref, n) for v, n in lv], pts, half


def compare(a):
    with open(a.csv, newline="") as f:
        rows = list(csv.reader(f))[1:]
    real = [(float(r[0]), float(r[1])) for r in rows]
    heads = [(float(r[0]), float(r[2])) for r in rows if len(r) > 2 and r[2]]
    with open(a.trace) as f:
        ev = [json.loads(line) for line in f]
    bench = [(e["t"] / 1e6, e["v"]) for e in ev if e.get("ch") == "plant.lumens"]
    if bench:
        bench.append((ev[-1]["t"] / 1e6, bench[-1][1]))
    if not real or not bench:
        sys.exit("no lux values in the CSV or no plant.lumens in the trace")
    t0, rs, r, rh = analyse(real)
    _, bs, b, bh = analyse(bench)
    print(f"turbo starts at {t0:.1f} s; 100 % is the start of turbo")
    print("\nsteps, brightest first (steps close to the dark value are left out)")
    print("        real  seen   bench")
    for i in range(max(len(rs), len(bs))):
        x = f"{rs[i][0]:6.1f}% {rs[i][1]:4d}x" if i < len(rs) else "      -     -"
        y = f"{bs[i][0]:6.1f}%" if i < len(bs) else "     -"
        print(f"{i + 1:3d} {x} {y}")
    print("\nturbo\n   s   real  bench   diff")
    for p in POINTS:
        if p in r and p in b:
            print(f"{p:4d} {r[p]:5.0f}% {b[p]:5.0f}% {r[p] - b[p]:+5.0f}")
    fmt = lambda h: "not reached" if h is None else f"{h:.0f} s"
    if heads:
        tb = analyse(bench)[0]
        th = [(e["t"] / 1e6, e["v"]) for e in ev if e.get("ch") == "plant.t_head"]
        # the model's head node is the LED side, the probe sits outside
        print("\nhead temperature, C\n   s   real  bench")
        for p in (0,) + POINTS:
            if t0 + p <= heads[-1][0] + 5:
                print(f"{p:4d} {held(heads, t0 + p):6.1f} {held(th, tb + p):6.1f}")
    print(f"half brightness: real {fmt(rh)}, bench {fmt(bh)}")


p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
sub = p.add_subparsers(required=True)
q = sub.add_parser("log", help="save the values of the sensor")
q.add_argument("url")
q.add_argument("csv")
q.add_argument("--seconds", type=float, default=1200)
q.set_defaults(run=log)
q = sub.add_parser("compare", help="compare a log with a bench trace")
q.add_argument("csv")
q.add_argument("trace")
q.set_defaults(run=compare)
a = p.parse_args()
a.run(a)
