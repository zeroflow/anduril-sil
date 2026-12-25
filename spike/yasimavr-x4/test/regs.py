# SPDX-License-Identifier: GPL-3.0-or-later
"""regs.py DIR: checks dir.elf (VPORTA.DIR write) and eeprom.elf (EEPROM write and read back) on yasimavr."""
import sys
import yasimavr.lib.core as core
from yasimavr.device_library import load_device
def run(elf, cycles):
    dev = load_device("attiny1616", False); fw = core.Firmware.read_elf(elf); fw.frequency = 0
    loop = core.SimLoop(dev); loop.set_fast_mode(True); dev.load_firmware(fw); p = core.DeviceDebugProbe(dev); loop.run(cycles)
    return dev, p
d = sys.argv[1]
dev, p = run(d + "/dir.elf", 1000)
print("vport ", "ok" if (p.read_ioreg(0x400), p.read_ioreg(0x420)) == (0xD0, 0x3B) else "FAIL", hex(p.read_ioreg(0x400)))
dev, p = run(d + "/eeprom.elf", 2000000)
got = [p.read_ioreg(0x1C + i) for i in range(4)]
print("eeprom", "ok" if got == [0x5A, 0xA5, 0xFF, 1] else "FAIL", [hex(x) for x in got])
