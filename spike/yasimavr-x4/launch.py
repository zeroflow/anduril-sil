#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-or-later
"""Command line of a host firmware (--bus PATH ...) for the AVR image in yasimavr."""
import argparse, ctypes, os
import yasimavr.lib._sip as sip
from yasimavr.device_library import load_device
here = os.path.dirname(os.path.abspath(__file__))
p = argparse.ArgumentParser()
p.add_argument("--bus", required=True); p.add_argument("--eeprom"); p.add_argument("--wall-limit", type=int, default=60)
p.add_argument("--adc-noise", type=float, default=0); p.add_argument("--seed", type=int, default=0)
a = p.parse_args()
dev = load_device("attiny1616", False)
if os.environ.get("YB_LOG"):
    dev.logger().set_level(int(os.environ["YB_LOG"]))
lib = ctypes.CDLL(os.path.join(here, "libbus.so"))
enc = lambda s: s.encode() if s else None
lib.yb_run(ctypes.c_void_p(sip.unwrapinstance(dev)), enc(os.path.join(here, "avr.elf")), enc(os.path.join(here, "avr.nm")),
           enc(a.bus), enc(a.eeprom), ctypes.c_double(a.adc_noise), ctypes.c_ulonglong(a.seed), a.wall_limit)
