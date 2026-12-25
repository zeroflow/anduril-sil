# SPDX-License-Identifier: GPL-3.0-or-later
"""check.py DIR: runs the programs of backend/yasimavr/test/ (DIR/NAME.elf,
built for the attiny1616) in the installed yasimavr, without this bench, and
prints what each shows and what the chip does. The numbers in ../README.md
come from it."""
import sys

import yasimavr.lib.core as core
from yasimavr.device_library import load_device

HZ = 10_000_000
VPORTA_DIR, PORTA_DIR, PORTA_OUT = 0x000, 0x400, 0x404
PORTB_DIR, PORTB_OUT, DAC0_DATA, TCA0_PERBUF = 0x420, 0x424, 0x6A1, 0xA36
# the results of cycles.c, in order; the first is the empty measurement
CYCLES = {"push": 1, "pop": 2, "st X": 1, "st Z+": 1, "std": 1, "ld": 2, "ldd": 2, "sts": 2, "lds": 3, "sbi": 1, "cbi": 1,
          "rcall": 2, "call": 3, "icall": 2, "ret": 4, "reti": 4, "lpm": 3}


def run(name, seconds, *regs, step=100):
    """The values of regs over time: [(cycle, value, ...)], one per change."""
    dev = load_device("attiny1616", False)
    fw = core.Firmware.read_elf(f"{sys.argv[1]}/{name}.elf")
    fw.frequency, fw.vcc, fw.aref = 0, 4.0, 1.0
    loop = core.SimLoop(dev)
    loop.set_fast_mode(True)
    dev.load_firmware(fw)
    probe = core.DeviceDebugProbe(dev)
    out, end = [], int(seconds * HZ)
    while loop.cycle() < end and loop.state() != core.AbstractSimLoop.State.Done:
        loop.run(step)
        # the data space has the registers at the same addresses
        now = tuple(int.from_bytes(bytes(probe.read_data(r, 2 if r == TCA0_PERBUF else 1)), "little") for r in regs)
        if not out or out[-1][1:] != now:
            out.append((loop.cycle(), *now))
    return out


def toggles(rows, mask, t0, t1):
    n, last = [], 0
    for t, v, *_ in rows:
        if (v ^ last) & mask and t0 <= t < t1:
            n.append(t)
        last = v
    return n


def show(patch, what, got, want):
    print(f"{patch}  {what:42s} {got!s:>24s}   chip: {want}")


rows = run("rtc", 2, PORTA_OUT, step=1000)
show("0001+0002", "periodic interrupts in 1 s", len(toggles(rows, 1, HZ, 2 * HZ)), 64)
show("0001+0002", "RTC overflows in 1 s", len(toggles(rows, 2, HZ, 2 * HZ)), 32)
rows = run("eeprom", 0.1, DAC0_DATA)
show("0003", "EEPROM bytes read back", [r[1] for r in rows if r[1]], [90, 165, 255])
show("0004", "PORTA.DIR after VPORTA.DIR = 208", run("vport", 0.001, PORTA_DIR)[-1][1], 208)
rows = run("adc1", 0.1, PORTA_OUT)
show("0005", "results on ADC0's and on ADC1's vector", (len(toggles(rows, 1, 0, HZ)), len(toggles(rows, 2, 0, HZ))), (0, 4807))
# a pause of the loop inside a measurement disturbs the timer, so each value
# comes from a run of its own; a program delay of 200 cycles follows each
seen = {}
for end in range(100, 5000, 50):
    v = run("cycles", end / HZ, TCA0_PERBUF, step=end)[-1][1]
    if v != 0xFFFF:
        seen.setdefault(v >> 8, []).append(v)
res = [max(set(v), key=v.count) for _, v in sorted(seen.items())]
base = res[0] & 255
wrong = {n: (v & 255) - base for (n, w), v in zip(CYCLES.items(), res[1:]) if (v & 255) - base != w}
show("0006", "instructions with a wrong cycle count", ", ".join(f"{n} {v} not {CYCLES[n]}" for n, v in wrong.items()) or "none", "none")
rows = [(t, a) for t, a, b in run("adc", 0.15, PORTA_OUT, PORTB_OUT) if b == 1]
at = toggles(rows, 1, HZ // 1000, HZ)
show("0007", "CPU cycles per result of 4 samples", round((at[-1] - at[0]) / (len(at) - 1), 1) if len(at) > 1 else None, 832)
show("0008", "TCB0.CTRLA after a write of 21", run("tcb", 0.001, PORTB_DIR)[-1][1], 21)
