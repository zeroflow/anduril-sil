# SPDX-License-Identifier: GPL-3.0-or-later
"""count.py DIR: PIT and RTC interrupt counts per simulated second."""
import sys
import yasimavr.lib.core as core
from yasimavr.device_library import load_device
for n, want in (("pit", (64, 0)), ("rtc", (64, 32)), ("stby", (64, 0)), ("pdown", (64, 0))):
    s = {l.split()[2]: int(l.split()[0], 16) & 0xffff for l in open(f"{sys.argv[1]}/{n}.nm")}
    dev = load_device("attiny1616", False); fw = core.Firmware.read_elf(f"{sys.argv[1]}/{n}.elf"); fw.frequency = 0; fw.vcc = 4.0; fw.aref = 1.0
    loop = core.SimLoop(dev); loop.set_fast_mode(True); dev.load_firmware(fw); p = core.DeviceDebugProbe(dev)
    rd = lambda a: int.from_bytes(bytes(p.read_data(a, 2)), "little")
    r = []
    for sec in range(3):
        a = (rd(s["pit"]), rd(s["ovf"])); loop.run(10_000_000); r.append((rd(s["pit"]) - a[0], rd(s["ovf"]) - a[1]))
    print(f"{n:6s} want {want}/s  got {r}  t={loop.cycle()/1e7:.3f} s  {'ok' if all(abs(x[0]-want[0])<=1 and abs(x[1]-want[1])<=1 for x in r) else 'WRONG'}")
