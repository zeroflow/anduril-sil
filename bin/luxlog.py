#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-or-later
"""Log a light sensor and compare the recording with the bench.

Two sources, told apart by their answer:
- phyphox on an Android phone: experiment "Light", menu, "Allow remote
  access". The phone shows an address such as http://PHONE:8080.
- an ESPHome light meter at http://ADDRESS: docs/hardware-checks/luxmeter.yaml
  (OPT101, volts), luxmeter-s3.yaml (TSL2561, lux) or the measuring tube with a
  VEML7700 (lux).

  bin/luxlog.py log http://PHONE:8080 out/x4.csv
  bin/luxlog.py compare out/x4.csv build/x4-check.ndjson
  bin/luxlog.py levels out/ramp.csv [out/ramp-other-aperture.csv]
"""
import argparse
import bisect
import csv
import http.client
import json
import math
import os
import statistics
import sys
import time
import urllib.error
import urllib.request

POINTS = (30, 60, 90, 120, 180, 240, 300, 360)  # s into turbo
LIMITS = {"V": 1.95, "lx": 1000.0}  # where each sensor stops being linear
NO_DATA = (urllib.error.URLError, OSError, http.client.HTTPException)
FLOORS = {"lux": 2.9, "volt": 0.006}  # 50 steps of the sensor


def get(base, path):
    with urllib.request.urlopen(f"{base}/{path}", timeout=5) as r:
        return json.load(r)


def control(base, cmd):
    if not get(base, f"control?cmd={cmd}").get("result"):
        sys.exit(f"phyphox refused '{cmd}'")


def unit_of(state):
    """The unit at the end of an ESPHome state such as "208.310 lx"."""
    unit = str(state).split(" ")[-1]
    return unit if unit in LIMITS else None


def save(path, rows, unit="V", marks=None):
    """marks: (t, None, head, ambient, number); None for a device without them."""
    header = ["t_s", "lux"] if len(rows[0]) == 2 else ["t_s", "lux" if unit == "lx" else "volt", "head_c", "ambient_c"]
    if marks is not None:
        header.append("marker")
        rows = sorted([(*r, None) for r in rows] + marks, key=lambda r: r[0])
    tmp = path + ".part"
    with open(tmp, "w", newline="") as f:
        w = csv.writer(f)
        w.writerow(header)
        w.writerows(rows)
    os.replace(tmp, path)


def fetch(base):
    b = get(base, "get?illum_time=full&illum=full")["buffer"]
    pairs = zip(b["illum_time"]["buffer"], b["illum"]["buffer"])
    return [(t, v) for t, v in pairs if t is not None and v is not None]


def states(base):
    """(name, value, state) from ESPHome's event stream; ends on an error.

    Invalid light values are left out. Other sensors give None, so that a lost
    temperature probe does not keep its last value. The text sensor "Light
    status" comes with the value None.
    """
    with urllib.request.urlopen(f"{base}/events", timeout=15) as r:
        for line in r:
            if not line.startswith(b"data: {"):
                continue
            try:
                d = json.loads(line[6:])
            except ValueError:
                continue
            if d.get("id") == "text_sensor/Light status":
                yield "light status", None, d.get("state", "")
            elif str(d.get("id", "")).startswith("sensor/"):
                name, v = d["id"].split("/")[-1].lower(), d.get("value")
                if not isinstance(v, (int, float)) or not math.isfinite(v):
                    v = None
                if v is not None or name != "light":
                    yield name, v, d.get("state", "")


def measurement(base, on):
    """Tell the light meter that a measurement runs, which keeps its LED dark.

    True if it has the switch, False if it says no, None without a clear answer.
    """
    url = f"{base}/switch/Measurement/turn_{'on' if on else 'off'}"
    try:
        with urllib.request.urlopen(url, data=b"", timeout=3):
            return True
    except urllib.error.HTTPError:
        return False
    except NO_DATA:
        return None


class Markers:
    """Turns the light meter's running marker number into marks with a time."""

    def __init__(self):
        self.last = None
        self.fresh = True  # the next number is the one sent on connecting

    def reconnected(self):
        self.fresh = True

    def new(self, n):
        """(number to record or None, remark) for a number from the device."""
        n, last, fresh = int(n), self.last, self.fresh
        self.last, self.fresh = n, False
        if last is None or n == last:
            return None, ""  # where the count stands, or the same number again
        if n < last:  # the device has restarted
            return (n, "") if n and not fresh else (None, "")
        lost = "" if n == last + 1 else f", {n - last - 1} before it lost"
        return n, lost + (", pressed while the connection was down: time too late" if fresh else "")


def until(a):
    return ("" if a.keep_going else "until turbo levels out, ") + f"at most {a.seconds:g} s"


def log_esphome(a, base):
    has_switch = None
    try:
        has_switch = measurement(base, True)
        if has_switch:
            time.sleep(2)  # the LED's flash must not reach the first values
        record_esphome(a, base, has_switch)
    except KeyboardInterrupt:  # before the recording began
        sys.exit("\nno values received")
    finally:
        if has_switch is not False and measurement(base, False) is not True and has_switch:
            print("could not end the measurement on the light meter; it does so itself after 25 min")


def record_esphome(a, base, has_switch):
    print(f"ESPHome light meter: logging to {a.csv} {until(a)}")
    begin, rows, temp, bad, shown, unit = time.monotonic(), [], {}, 0, 0, None
    now = lambda: time.monotonic() - begin
    done = warned = gaps = False
    status = None  # stays None on a device that does not report it
    marks, markers = None, Markers()
    renew = 600  # the switch goes off by itself after 25 min
    try:
        while not done and now() < a.seconds and bad < 15:
            try:
                markers.reconnected()
                for name, v, state in states(base):
                    if now() >= a.seconds:
                        break
                    if has_switch and now() >= renew:
                        renew = now() + 600
                        measurement(base, True)
                    if name in ("head", "ambient"):
                        temp[name] = v
                    if name == "light status" and state != status:
                        status = state
                        if state not in ("ok", ""):
                            gaps = True
                            print(f"\n{now():6.1f} s  light sensor: {state}, no light values")
                    if name == "marker" and v is not None:
                        marks = [] if marks is None else marks
                        n, remark = markers.new(v)
                        if n is not None:
                            t = round(now(), 3)
                            marks.append((t, None, temp.get("head"), temp.get("ambient"), n))
                            print(f"\nmarker {n} at {t:.1f} s{remark}")
                            if rows:
                                save(a.csv, rows, unit, marks)
                    if name != "light":
                        continue
                    bad = 0
                    unit = unit or unit_of(state) or "V"
                    rows.append((round(now(), 3), v, temp.get("head"), temp.get("ambient")))
                    if v > LIMITS[unit] and not warned and status is None:
                        warned = True
                        print("\nnear the sensor's limit: more distance or a smaller aperture")
                    if now() - shown >= 2:
                        shown = now()
                        save(a.csv, rows, unit, marks)
                        print(f"\r{shown:6.1f} s  {v:8.4f} {unit}  head {temp.get('head')} C  {len(rows)} values", end="", flush=True)
                        if not a.keep_going and levelled(rows, shown):
                            print("\nturbo has levelled out")
                            done = True
                    if done:
                        break
                else:
                    raise OSError("stream ended")
            except NO_DATA as e:
                bad += 1
                renew = 0  # it may have restarted
                print(f"\nno data ({e}), retry {bad}")
                time.sleep(2)
    except KeyboardInterrupt:
        pass
    if not rows:
        sys.exit("\nno values received")
    save(a.csv, rows, unit, marks)
    print(f"\n{len(rows)} values in {a.csv}" + (f", {len(marks)} markers" if marks else ""))
    if gaps:
        print("WARNING: the light sensor was saturated or did not answer; the light curve has gaps")


def is_esphome(base):
    try:
        with urllib.request.urlopen(f"{base}/events", timeout=5) as r:
            return r.headers.get_content_type() == "text/event-stream"
    except (urllib.error.URLError, OSError):
        return False


def log(a):
    base = a.url.rstrip("/")
    if a.seconds is None:
        a.seconds = 21600 if a.keep_going else 1200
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
    print(f"logging to {a.csv} {until(a)}")
    begin, rows, bad = time.monotonic(), [], 0
    end = begin + a.seconds
    try:
        while time.monotonic() < end:
            time.sleep(min(2, max(0, end - time.monotonic())))
            try:
                rows, bad = fetch(base) or rows, 0
            except (*NO_DATA, ValueError) as e:
                bad += 1
                print(f"\nno data ({e}), retry {bad}")
                if bad == 15:
                    break
                continue
            if rows:
                save(a.csv, rows)
                print(f"\r{rows[-1][0]:6.1f} s  {rows[-1][1]:9.1f} lx  {len(rows)} values", end="", flush=True)
                if not a.keep_going and levelled(rows, time.monotonic() - begin):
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


def plateaus(g, floor):
    """(start, median) of each brightness held for 1.5 s, in order of time."""
    found, i = [], 0
    while i + 6 <= len(g):
        j = i + 6  # 1.5 s
        if max(v for _, v in g[i:j]) > 1.15 * min(v for _, v in g[i:j]) or g[i][1] < floor:
            i += 1
            continue
        mid = statistics.median(v for _, v in g[i:j])
        while j < len(g) and mid / 1.15 < g[j][1] < mid * 1.15:
            j += 1
        found.append((g[i][0], statistics.median(v for _, v in g[i:j])))
        i = j
    return found


def steps(g, floor):
    """Brightness of each distinct step, brightest first, with its count."""
    groups = []
    for v in sorted((v for _, v in plateaus(g, floor)), reverse=True):
        if groups and groups[-1][-1] < 1.25 * v:
            groups[-1].append(v)
        else:
            groups.append([v])
    return [(statistics.median(x), len(x)) for x in groups]


def lit(rows):
    """The values above the dark value, and that value.

    The light is off during the first 2 s, but the room can still be lit then:
    if it is darker for 2 s later on, that counts.
    """
    g = grid(rows)
    dark = statistics.median(v for _, v in g[:8])
    dark = min([dark] + [max(v for _, v in g[i:i + 8]) for i in range(len(g) - 7)])
    return [(t, max(v - dark, 0)) for t, v in g], dark


def analyse(rows):
    """Start of turbo, steps before it and the curve after it, in percent."""
    g, dark = lit(rows)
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


def compare_levels(a, b, floor):
    """(a, b, deviation of b/a from the median ratio in percent) per level.

    Both lists are brightest first. Pairs with a value below floor are left
    out. A ratio that changes with the brightness means a nonlinear sensor.
    """
    if len(a) != len(b):
        raise ValueError(f"{len(a)} levels in one recording, {len(b)} in the other")
    pairs = [(x, y) for x, y in zip(a, b) if min(x, y) >= floor]
    if not pairs:
        return []
    mid = statistics.median(y / x for x, y in pairs)
    return [(x, y, 100 * (y / x / mid - 1)) for x, y in pairs]


def shifted(a, b):
    """Whether the levels fit clearly better when one list skips its brightest.

    That happens when one recording lacks the top step: the counts can still
    agree, because the darker recording also loses steps at the dark end.
    """
    def misfit(x, y):
        q = [w / v for v, w in zip(x, y)]
        return max(abs(100 * (k / statistics.median(q) - 1)) for k in q) if len(q) > 1 else math.inf

    return min(misfit(a[1:], b), misfit(a, b[1:])) + 2 < misfit(a, b)


def read(path):
    """Column names and rows of a recording."""
    with open(path, newline="") as f:
        head, *rows = csv.reader(f)
    return head, rows


def light_rows(rows):
    """The rows with a light value; those of markers have none."""
    return [r for r in rows if r[1]]


def print_markers(head, rows, t0=None):
    """The markers of a recording with the light and head temperature then."""
    marks = [r for r in rows if len(r) > 4 and r[4]]
    if not marks:
        return
    light = [(float(r[0]), float(r[1])) for r in light_rows(rows)]
    print(f"\nmarkers\n   #       s  {'turbo s  ' if t0 is not None else ''}{head[1]:>9}  head C")
    for r in marks:
        t = float(r[0])
        recent = [v for s, v in light if t - 3 < s <= t]  # none: the sensor was saturated or lost
        value = f"{recent[-1]:9.{4 if head[1] == 'volt' else 2}f}" if recent else f"{'-':>9}"
        turbo = f"{t - t0:7.1f}  " if t0 is not None else ""
        print(f"{r[4]:>4} {t:7.1f}  {turbo}{value}  {r[2] and format(float(r[2]), '.1f') or '-':>6}")


def levels(a):
    if a.each and a.csv2:
        sys.exit("--each takes one recording")
    show_levels(a)
    for path in filter(None, (a.csv, a.csv2)):
        print_markers(*read(path))


def show_levels(a):
    files = []
    for path in filter(None, (a.csv, a.csv2)):
        head, rows = read(path)
        rows = light_rows(rows)
        if not rows:
            sys.exit(f"no values in {path}")
        files.append((head[1], lit([(float(r[0]), float(r[1])) for r in rows])[0]))
    if len({unit for unit, _ in files}) > 1:
        sys.exit("one recording is in lux, the other in volts")
    unit, g = files[0]
    floor = FLOORS.get(unit, FLOORS["lux"]) if a.floor is None else a.floor
    digits = 4 if unit == "volt" else 2
    if a.each:
        found = plateaus(g, floor)
        if not found:
            sys.exit(f"no level above {floor:g}")
        mean = statistics.fmean(v for _, v in found)
        print(f"      s {unit:>9}  from mean")
        for t, v in found:
            print(f"{t:7.1f} {v:9.{digits}f} {100 * (v / mean - 1):+9.1f} %")
        worst = max(abs(v / mean - 1) for _, v in found)
        print(f"{len(found)} levels, mean {mean:.{digits}f}, largest deviation {100 * worst:.1f} %")
        values = [v for _, v in found]
        print(f"highest to lowest {100 * (max(values) / min(values) - 1):.1f} %")
        return
    if not a.csv2:
        found = steps(g, floor)
        if not found:
            sys.exit(f"no level above {floor:g}")
        print(f"{unit:>9}  seen")
        for v, n in found:
            print(f"{v:9.{digits}f} {n:4d}x")
        return
    # Look for the same steps in both: the brighter recording also shows steps
    # that the other loses in the noise. Half the floor keeps a step close to
    # it from counting in one recording only.
    tops = [peak(g) for _, g in files]
    if min(tops) < floor:
        sys.exit(f"no level above {floor:g} in one recording")
    x, y = ([v for v, _ in steps(g, floor / 2 * top / min(tops))] for (_, g), top in zip(files, tops))
    try:
        found = compare_levels(x, y, floor)
    except ValueError as e:
        sys.exit(f"{e}: record the same steps twice, or set --floor between two steps")
    if shifted(*([v for v, _ in steps(g, FLOORS.get(unit, FLOORS["lux"]) / 2)] for _, g in files)):
        sys.exit("one recording lacks the brightest step: record the same steps twice")
    if not found:
        sys.exit(f"no level above {floor:g} in both recordings")
    print(f"{unit + ' 1':>9} {unit + ' 2':>9}  ratio  from median")
    for v, w, d in found:
        print(f"{v:9.{digits}f} {w:9.{digits}f} {w / v:6.3f} {round(d, 1) + 0.0:+9.1f} %")
    print(f"largest deviation {max(abs(d) for _, _, d in found):.1f} %")


def compare(a):
    head, every = read(a.csv)
    rows = light_rows(every)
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
    print_markers(head, every, t0)


def main(argv=None):
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(required=True)
    q = sub.add_parser("log", help="save the values of the sensor")
    q.add_argument("url")
    q.add_argument("csv")
    q.add_argument("--keep-going", action="store_true", help="do not end when turbo has levelled out")
    q.add_argument("--seconds", type=float, help="longest recording (default 1200, with --keep-going 21600)")
    q.set_defaults(run=log)
    q = sub.add_parser("compare", help="compare a log with a bench trace")
    q.add_argument("csv")
    q.add_argument("trace")
    q.set_defaults(run=compare)
    q = sub.add_parser("levels", help="list the held brightness levels, or compare those of two recordings")
    q.add_argument("csv")
    q.add_argument("csv2", nargs="?")
    q.add_argument("--floor", type=float, help="leave out darker levels (default 2.9 lx or 0.006 V)")
    q.add_argument("--each", action="store_true", help="every level in order of time, with its deviation from the mean")
    q.set_defaults(run=levels)
    a = p.parse_args(argv)
    a.run(a)


if __name__ == "__main__":
    main()
