# SPDX-License-Identifier: GPL-3.0-or-later
"""Spike: does the unmodified lume-x1 (attiny1616) firmware run in yasimavr?
yasim_probe.py ELF NM: one click at 1.5 s, one at 4 s; prints UI state, level, DAC, voltage."""
import sys, time
import yasimavr.lib.core as core
import yasimavr.lib.arch_xt as xt
from yasimavr.device_library import load_device
elf, nm = sys.argv[1:3]
syms = {}; states = {}
for l in open(nm):
    a, t, n = l.split(); a = int(a, 16); syms[n] = a & 0xffff
    if t in "tT" and n.endswith("_state"): states[a // 2] = n
dev = load_device("attiny1616", True)
fw = core.Firmware.read_elf(elf); fw.frequency = 20_000_000; fw.vcc = 4.0; fw.aref = 1.0
loop = core.SimLoop(dev); loop.set_fast_mode(True)
dev.load_firmware(fw)
probe = core.DeviceDebugProbe(dev)
sw = dev.find_pin("PC3")
def button(p): sw.set_external_state("L" if p else "H")
button(0)
rd = lambda a, n=1: int.from_bytes(bytes(probe.read_data(a, n)), "little")
last = None; w0 = time.time(); step = 20_000
for ms in range(0, 7000):
    if ms in (1500, 4000): button(1)
    if ms in (1560, 4060): button(0)
    loop.run(step)
    now = (states.get(rd(syms["current_state"], 2), "?"), rd(syms["actual_level"]), rd(syms["voltage"]) / 50, rd(0x06A1))
    if now != last: print(f"{ms:5d} ms cyc {loop.cycle()} state {now[0]} level {now[1]} vbat {now[2]:.2f} DAC {now[3]}", flush=True); last = now
    if dev.state() in (core.Device.State.Done, core.Device.State.Crashed): print("stopped", dev.state(), hex(probe.read_pc())); break
print(f"wall {time.time()-w0:.1f} s for {loop.cycle()/20e6:.1f} s at 20 MHz")
