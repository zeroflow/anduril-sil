#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-or-later
"""Tests for luxlog.py: python3 bin/test_luxlog.py -v"""
import argparse
import contextlib
import http.client
import http.server
import io
import itertools
import json
import os
import sys
import tempfile
import threading
import time
import types
import unittest
from unittest import mock

sys.dont_write_bytecode = True
import luxlog  # noqa: E402


class Clock:
    """Stands in for the time module; the fake sensor moves it on."""

    def __init__(self):
        self.t = 0.0

    def monotonic(self):
        return self.t

    def sleep(self, s):
        self.t += s


class TempDir(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dir = tmp.name

    def path(self, name):
        return os.path.join(self.dir, name)

    def write(self, name, header, rows):
        with open(self.path(name), "w") as f:
            f.write(header + "\n")
            f.writelines(",".join(map(str, r)) + "\n" for r in rows)
        return self.path(name)

    def main(self, *argv):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            luxlog.main(list(argv))
        return out.getvalue()


def stream(*events):
    """An answer of ESPHome's web server with these sensor events."""
    lines = [b"event: state\n"]
    for name, value, state in events:
        d = {"id": f"sensor/{name}", "value": value, "state": state}
        lines.append(b"data: " + json.dumps(d).encode() + b"\n")
    return io.BytesIO(b"".join(lines))


class Units(TempDir):
    def saved_header(self, rows, unit):
        luxlog.save(self.path("h.csv"), rows, unit)
        with open(self.path("h.csv")) as f:
            return f.readline().strip()

    def test_unit_of(self):
        self.assertEqual(luxlog.unit_of("208.310 lx"), "lx")
        self.assertEqual(luxlog.unit_of("1.51234 V"), "V")
        self.assertIsNone(luxlog.unit_of("NA"))
        self.assertIsNone(luxlog.unit_of(""))

    def test_header(self):
        rows = [(0.0, 5.0, None, None)]
        self.assertEqual(self.saved_header(rows, "lx"), "t_s,lux,head_c,ambient_c")
        self.assertEqual(self.saved_header(rows, "V"), "t_s,volt,head_c,ambient_c")

    def test_phyphox_header(self):
        self.assertEqual(self.saved_header([(0.0, 5.0)], "lx"), "t_s,lux")

    def read_states(self, *events):
        with mock.patch.object(luxlog.urllib.request, "urlopen", return_value=stream(*events)):
            return list(luxlog.states("http://x"))

    def test_states_skips_nan(self):
        got = self.read_states(
            ("Light", 5.0, "5.000 lx"), ("Light", float("nan"), "NA"), ("Light", None, "NA"), ("Light", 6.0, "6.000 lx")
        )
        self.assertEqual([v for _, v, _ in got], [5.0, 6.0])
        self.assertEqual(got[0], ("light", 5.0, "5.000 lx"))

    def test_states_reports_a_lost_probe(self):
        # a stale head temperature would look like a real one
        got = self.read_states(("Head", 40.0, "40.0 C"), ("Head", None, "NA"))
        self.assertEqual([v for _, v, _ in got], [40.0, None])


class Log(TempDir):
    def record(self, light, unit="lx", **options):
        """Run log_esphome on light(t), two values a second."""
        clock = Clock()

        def states(base):
            while True:
                clock.t += 0.5
                v = light(clock.t)
                yield "head", 30.0, "30.0 C"
                if v is not None:
                    yield "light", v, f"{v:.3f} {unit}"

        a = argparse.Namespace(**{"csv": self.path("log.csv"), "seconds": 600, "keep_going": False, **options})
        out = io.StringIO()
        patches = {"time": clock, "states": states, "measurement": lambda base, on: False}
        with mock.patch.multiple(luxlog, **patches), contextlib.redirect_stdout(out):
            luxlog.log_esphome(a, "http://x")
        with open(a.csv) as f:
            lines = f.read().splitlines()
        return out.getvalue(), lines[0], [float(x.split(",")[0]) for x in lines[1:]]

    @staticmethod
    def turbo(t):
        return 200.0 if t < 30 else 40.0

    def test_warns_once_and_keeps_recording(self):
        out, header, ts = self.record(lambda t: 1200.0, seconds=60)
        self.assertEqual(out.count("sensor's limit"), 1)
        self.assertGreaterEqual(ts[-1], 59)
        self.assertEqual(header, "t_s,lux,head_c,ambient_c")

    def test_volts_still_work(self):
        out, header, _ = self.record(lambda t: 1.96, unit="V", seconds=20)
        self.assertEqual(out.count("sensor's limit"), 1)
        self.assertEqual(header, "t_s,volt,head_c,ambient_c")

    def test_ends_when_levelled(self):
        out, _, ts = self.record(self.turbo)
        self.assertLess(ts[-1], 300)
        self.assertIn("until turbo levels out", out)

    def test_keep_going(self):
        out, _, ts = self.record(self.turbo, keep_going=True)
        self.assertGreaterEqual(ts[-1], 599)
        self.assertNotIn("levels out", out)

    def test_ends_in_time_without_light_values(self):
        _, _, ts = self.record(lambda t: 5.0 if t < 10 else None, seconds=60)
        self.assertLess(ts[-1], 11)

    def test_goes_on_after_a_broken_chunk(self):
        def light(t):
            if t == 10:
                raise http.client.IncompleteRead(b"")
            return 5.0

        out, _, ts = self.record(light, seconds=30)
        self.assertIn("retry 1", out)
        self.assertGreaterEqual(ts[-1], 29)

    def test_default_duration(self):
        for extra, seconds in ([], 1200), (["--keep-going"], 21600), (["--keep-going", "--seconds", "5"], 5):
            with mock.patch.object(luxlog, "is_esphome", return_value=True):
                with mock.patch.object(luxlog, "log_esphome") as run:
                    self.main("log", "http://x", self.path("new.csv"), *extra)
            self.assertEqual(run.call_args[0][0].seconds, seconds)


class Meter(http.server.BaseHTTPRequestHandler):
    """The web server of ESPHome 2026.12.2 as far as luxlog uses it.

    Framing as in web_server/sse_chunk.cpp, documents as in web_server.cpp:
    first a ping with the configuration, then every entity with all details,
    then bare states. A failed reading is null with the state "NA".
    """

    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def chunk(self, body):
        self.wfile.write(b"%08x\r\n" % len(body) + body + b"\r\n")

    def event(self, kind, doc, head=""):
        text = json.dumps(doc, separators=(",", ":"), ensure_ascii=False)
        self.chunk(f"{head}event: {kind}\r\ndata: {text}\r\n\r\n".encode())

    def entity(self, name, value, state, detail=False):
        domain = {"Light status": "text_sensor", "Measurement": "switch"}.get(name, "sensor")
        more = {"domain": domain, "name": name, "icon": "", "entity_category": 0} if detail else {}
        self.event("state", {"id": f"{domain}/{name}", **more, "value": value, "state": state})

    def do_GET(self):
        self.server.streams += 1
        script = self.server.script(self.server.streams)
        self.close_connection = True
        try:
            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream")
            self.send_header("Transfer-Encoding", "chunked")
            self.end_headers()
            self.wfile.write(b"2\r\n\r\n\r\n")
            title = {"title": "Luxmeter S3", "comment": "", "ota": False, "log": False, "lang": "en", "uptime": 9}
            self.event("ping", title, "retry: 30000\r\nid: 9000\r\n")
            for i, (name, value, state) in enumerate(script):
                self.entity(name, value, state, detail=i < 3)
        except OSError:  # luxlog has closed the stream
            pass

    def do_POST(self):
        self.server.posts.append((self.path, self.headers["Content-Length"], self.headers["Content-Type"]))
        self.send_response(200 if self.server.has_switch else 404)
        self.send_header("Content-Length", "0")
        self.end_headers()


def light(v):
    return "Light", v, "NA" if v is None else f"{v:.2f} lx"


def head(v):
    return "Head", v, "NA" if v is None else f"{v:.2f} °C"


def marker(n):
    return "Marker", n, str(n)


class Device(TempDir):
    """The whole path from the event stream to the CSV over a real socket."""

    ON = ("/switch/Measurement/turn_on", "0", "application/x-www-form-urlencoded")
    OFF = ("/switch/Measurement/turn_off", *ON[1:])

    def record(self, *streams, has_switch=True, argv=("--seconds", "0.8"), sleep=None):
        """Each stream is a list of entities; the last one then stays open."""

        def script(n):
            n -= 2  # the first request comes from is_esphome()
            if not 0 <= n < len(streams):
                return
            yield from streams[n]
            while n == len(streams) - 1:
                time.sleep(0.1)
                yield "Uptime", 1, "1 s"

        server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Meter)
        server.daemon_threads, server.script, server.streams = True, script, 0
        server.posts, server.has_switch = [], has_switch
        threading.Thread(target=server.serve_forever, args=(0.01,), daemon=True).start()
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        clock = types.SimpleNamespace(monotonic=time.monotonic, sleep=sleep or (lambda s: time.sleep(min(s, 0.1))))
        with mock.patch.object(luxlog, "time", clock):
            try:
                out = self.main("log", f"http://127.0.0.1:{server.server_port}", self.path("d.csv"), *argv)
            finally:
                self.posts = server.posts
        with open(self.path("d.csv")) as f:
            header, *rows = f.read().splitlines()
        return out, header, [r.split(",") for r in rows]

    def test_values_and_switch(self):
        out, header, rows = self.record([light(0.0), head(24.5), ("Ambient", 22.0, "22.00 °C"), light(208.31)])
        self.assertEqual(header, "t_s,lux,head_c,ambient_c")
        self.assertEqual([r[1:] for r in rows], [["0.0", "", ""], ["208.31", "24.5", "22.0"]])
        self.assertEqual(self.posts, [self.ON, self.OFF])
        self.assertNotIn("WARNING", out)

    def test_device_without_the_switch(self):
        waits = []
        _, header, rows = self.record([light(5.0)], has_switch=False, sleep=waits.append)
        self.assertEqual(self.posts, [self.ON])
        self.assertNotIn(2, waits)
        self.assertEqual((header, len(rows)), ("t_s,lux,head_c,ambient_c", 1))

    def test_ctrl_c_ends_the_measurement(self):
        def interrupted(base):
            yield "light", 5.0, "5.00 lx"
            raise KeyboardInterrupt

        with mock.patch.object(luxlog, "states", interrupted):
            _, _, rows = self.record([])
        self.assertEqual(len(rows), 1)
        self.assertEqual(self.posts, [self.ON, self.OFF])

    def test_ctrl_c_in_the_wait_ends_the_measurement(self):
        with self.assertRaises(SystemExit):
            self.record([light(5.0)], sleep=mock.Mock(side_effect=KeyboardInterrupt))
        self.assertEqual(self.posts, [self.ON, self.OFF])

    def test_saturation_is_visible(self):
        status = lambda s: ("Light status", s, s)
        out, _, rows = self.record(
            [light(1500.0), status("ok"), light(1501.0), light(None), status("saturated"), light(None), light(1400.0), status("ok")]
        )
        self.assertEqual([r[1] for r in rows], ["1500.0", "1501.0", "1400.0"])
        self.assertIn("light sensor: saturated", out)
        self.assertIn("WARNING", out)

    def test_own_status_replaces_the_general_limit(self):
        out, _, _ = self.record([("Light status", "ok", "ok"), light(1500.0)])
        self.assertNotIn("sensor's limit", out)

    def test_markers(self):
        out, header, rows = self.record([marker(0), head(30.5), light(10.0), marker(1), light(11.0), marker(1), marker(2)])
        self.assertEqual(header, "t_s,lux,head_c,ambient_c,marker")
        self.assertEqual([r[1:] for r in rows if r[4]], [["", "30.5", "", "1"], ["", "30.5", "", "2"]])
        self.assertEqual([r[1] for r in rows if not r[4]], ["10.0", "11.0"])
        self.assertRegex(out, r"marker 1 at \d+\.\d s\n")
        self.assertIn("2 markers", out)

    def test_marker_count_from_before_is_no_press(self):
        _, _, rows = self.record([marker(4), light(10.0), marker(5)])
        self.assertEqual([r[4] for r in rows if r[4]], ["5"])

    def test_reconnect(self):
        first = [marker(0), light(10.0), marker(1), marker(2)]
        out, _, rows = self.record(first, [marker(2), light(11.0), marker(3)])
        self.assertEqual([r[4] for r in rows if r[4]], ["1", "2", "3"])
        self.assertIn("retry 1", out)
        self.assertEqual(self.posts, [self.ON, self.ON, self.OFF])  # it may have restarted


class Marks(unittest.TestCase):
    def test_lost_and_late(self):
        m = luxlog.Markers()
        self.assertEqual(m.new(0.0), (None, ""))
        self.assertEqual(m.new(1.0), (1, ""))
        self.assertEqual(m.new(4.0), (4, ", 2 before it lost"))
        m.reconnected()
        n, remark = m.new(5.0)
        self.assertEqual(n, 5)
        self.assertIn("time too late", remark)

    def test_restarted_device(self):
        m = luxlog.Markers()
        for n in 0, 1, 2:
            m.new(n)
        m.reconnected()
        self.assertEqual([m.new(n)[0] for n in (0, 0, 1)], [None, None, 1])


class Renew(TempDir):
    def test_switch_is_renewed(self):
        clock, calls = Clock(), []

        def states(base):
            while True:
                clock.t += 1
                yield "light", 5.0, "5.0 lx"

        a = argparse.Namespace(csv=self.path("r.csv"), seconds=3000, keep_going=True)
        patches = {"time": clock, "states": states, "measurement": lambda base, on: calls.append((clock.t, on)) or True}
        with mock.patch.multiple(luxlog, **patches), contextlib.redirect_stdout(io.StringIO()):
            luxlog.log_esphome(a, "http://x")
        on = [t for t, state in calls if state]
        self.assertLess(max(b - a for a, b in zip(on, on[1:])), 25 * 60 / 2)
        self.assertEqual(calls[-1][1], False)


class Levels(TempDir):
    def test_same_ratio(self):
        r = luxlog.compare_levels([100, 50, 10], [400, 200, 40], floor=2.9)
        self.assertEqual(len(r), 3)
        self.assertTrue(all(abs(d) < 0.01 for _, _, d in r))

    def test_nonlinear_step_shows(self):
        r = luxlog.compare_levels([100, 50, 10], [440, 200, 40], floor=2.9)
        self.assertAlmostEqual(r[0][2], 10.0, places=1)

    def test_floor_drops_dark_steps(self):
        self.assertEqual(len(luxlog.compare_levels([100, 50, 1], [400, 200, 4], floor=2.9)), 2)

    def test_count_mismatch(self):
        with self.assertRaises(ValueError):
            luxlog.compare_levels([100, 50], [400, 200, 40], floor=2.9)

    def ramp(self, name, levels, header="t_s,lux,head_c,ambient_c", dark=0.1, gap=False):
        """5 s dark, then 4 s at each level, two values a second."""
        parts = [(dark, 5)]
        for v in levels:
            parts += [(v + dark, 4)] + ([(dark, 3)] if gap else [])
        values = itertools.chain.from_iterable([v] * (2 * s) for v, s in parts)
        return self.write(name, header, [(i / 2, round(v, 4), "", "") for i, v in enumerate(values)])

    def test_one_file(self):
        out = self.main("levels", self.ramp("a.csv", [10, 50, 100, 50, 10]))
        self.assertRegex(out, r"100\.00 +1x")
        self.assertRegex(out, r"50\.00 +2x")

    def test_two_files(self):
        # the darkest steps are lost in one recording and seen in the other
        steps = [0.1, 0.54, 3, 10, 30, 62, 116]
        out = self.main("levels", self.ramp("a.csv", steps), self.ramp("b.csv", [6 * x for x in steps]))
        self.assertEqual(out.count("+0.0"), 5)

    def test_two_files_mismatch_is_an_error(self):
        a, b = self.ramp("a.csv", [10, 50, 100]), self.ramp("b.csv", [20, 40, 100, 200])
        with self.assertRaisesRegex(SystemExit, "3.*4"):
            self.main("levels", a, b)

    def test_missing_top_step_is_an_error(self):
        steps = [0.54, 2.9, 10.4, 31, 62, 116]
        for factor in 2, 4.5, 6, 7:
            for floor in "2.9", "20":
                with self.subTest(factor=factor, floor=floor):
                    a, b = self.ramp("a.csv", steps[:-1]), self.ramp("b.csv", [factor * x for x in steps])
                    for pair in (a, b), (b, a):
                        with self.assertRaisesRegex(SystemExit, "same steps"):
                            self.main("levels", *pair, "--floor", floor)

    def test_nonlinear_top_is_not_a_missing_step(self):
        steps = [0.54, 3, 10.4, 31, 62, 116]
        b = [6 * x for x in steps[:-1]] + [6 * 116 * 0.88]
        out = self.main("levels", self.ramp("a.csv", steps), self.ramp("b.csv", b))
        self.assertIn("largest deviation 12.0 %", out)

    def test_each_shows_the_span(self):
        out = self.main("levels", self.ramp("a.csv", [5, 5, 4.65], gap=True), "--each")
        self.assertRegex(out, r"highest to lowest 7\.5 %")

    def test_each(self):
        out = self.main("levels", self.ramp("a.csv", [10, 10.4, 9.6], gap=True), "--each")
        self.assertRegex(out, r"mean +10\.00")
        self.assertRegex(out, r"largest deviation +4\.0 %")

    def test_each_takes_one_file(self):
        a = self.ramp("a.csv", [10])
        with self.assertRaises(SystemExit):
            self.main("levels", a, a, "--each")

    def test_volt_file(self):
        out = self.main("levels", self.ramp("v.csv", [0.5, 1.5], header="t_s,volt,head_c,ambient_c", dark=0.001))
        self.assertRegex(out, r"1\.5000 +1x")

    def test_no_light(self):
        with self.assertRaisesRegex(SystemExit, "no level"):
            self.main("levels", self.ramp("a.csv", [0]))


class Compare(TempDir):
    def test_room_light_at_the_start(self):
        # brighter than the light late in turbo: subtracted, it looked switched off
        def rows(start):
            return ([(t / 2, start) for t in range(40)] + [(20 + t / 2, 0) for t in range(20)]
                    + [(30 + t / 2, 600) for t in range(40)] + [(50 + t / 2, 200) for t in range(200)])
        _, _, lit, _ = luxlog.analyse(rows(290))
        self.assertEqual(lit, luxlog.analyse(rows(0))[2])
        self.assertAlmostEqual(lit[30], 100 / 3)

    def test_reads_old_volt_file(self):
        values = [(t / 2, 0.001 if t < 20 else 1.5, 30.0, 22.0) for t in range(200)]
        out = self.compare(self.write("v.csv", "t_s,volt,head_c,ambient_c", values))
        self.assertRegex(out, r"60 +100% +100% +\+0")
        self.assertNotIn("markers", out)

    def test_markers(self):
        values = [(t / 2, 0.5 if t < 20 else 200.0, 30 + t / 10, 22.0, "") for t in range(200)]
        plain = self.compare(self.write("p.csv", "t_s,lux,head_c,ambient_c,marker", values))
        marks = [(5.2, "", 31.0, 22.0, 1), (40.2, "", 38.0, 22.0, 2), (110.0, "", "", "", 3)]
        csv = self.write("m.csv", "t_s,lux,head_c,ambient_c,marker", sorted(values + marks))
        out = self.compare(csv)
        self.assertTrue(out.startswith(plain))  # markers change nothing in the evaluation
        self.assertRegex(plain, r"head temperature, C\n.*\n +0 +32\.0 +25\.0")
        self.assertRegex(out, r" 1 +5\.2 +-4\.8 +0\.50 +31\.0")
        self.assertRegex(out, r" 2 +40\.2 +30\.2 +200\.00 +38\.0")
        self.assertRegex(out, r" 3 +110\.0 +100\.0 +- +-")  # no light value near it
        self.assertRegex(self.main("levels", csv), r"199\.50 +1x(.*\n)+markers\n(.*\n) +1 +5\.2 +0\.50")

    def compare(self, csv):
        with open(self.path("t.ndjson"), "w") as f:
            for t, v in (0, 0), (10, 2000), (100, 2000):
                f.write(json.dumps({"t": t * 1e6, "ch": "plant.lumens", "v": v}) + "\n")
                f.write(json.dumps({"t": t * 1e6, "ch": "plant.t_head", "v": 25}) + "\n")
        return self.main("compare", csv, self.path("t.ndjson"))


if __name__ == "__main__":
    unittest.main()
