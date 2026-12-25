#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-or-later
"""Tests for luxlog.py: python3 bin/test_luxlog.py -v"""
import argparse
import contextlib
import http.client
import io
import itertools
import json
import os
import sys
import tempfile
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
        with mock.patch.object(luxlog, "time", clock), mock.patch.object(luxlog, "states", states):
            with contextlib.redirect_stdout(out):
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
    def test_reads_old_volt_file(self):
        values = [(t / 2, 0.001 if t < 20 else 1.5, 30.0, 22.0) for t in range(200)]
        csv = self.write("v.csv", "t_s,volt,head_c,ambient_c", values)
        with open(self.path("t.ndjson"), "w") as f:
            for t, v in (0, 0), (10, 2000), (100, 2000):
                f.write(json.dumps({"t": t * 1e6, "ch": "plant.lumens", "v": v}) + "\n")
                f.write(json.dumps({"t": t * 1e6, "ch": "plant.t_head", "v": 25}) + "\n")
        out = self.main("compare", csv, self.path("t.ndjson"))
        self.assertRegex(out, r"60 +100% +100% +\+0")


if __name__ == "__main__":
    unittest.main()
