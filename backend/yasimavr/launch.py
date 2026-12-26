# SPDX-License-Identifier: GPL-3.0-or-later
"""Entry point of anduril-host (build.sh): builds the chip model, for which
yasimavr needs Python, and hands over to bus.cpp, which never returns."""
import ctypes
import os
import sys

import yasimavr.lib._sip as sip
from yasimavr.device_library import load_device

here = os.path.dirname(os.path.abspath(__file__))
args = [os.fsencode(a) for a in sys.argv[1:]]
argv = (ctypes.c_char_p * (len(args) + 1))(*args, None)     # must outlive the run
bus = ctypes.CDLL(os.path.join(here, "libbus.so"))
bus.yb_args.restype = bus.yb_run.restype = None
bus.yb_mcu.restype = ctypes.c_char_p
bus.yb_args(len(args), argv)
device = load_device(bus.yb_mcu().decode(), False)
bus.yb_run(ctypes.c_void_p(sip.unwrapinstance(device)), os.fsencode(os.path.join(here, "avr.elf")),
           os.fsencode(os.path.join(here, "avr.nm")))
