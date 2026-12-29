#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-or-later
"""Write the C file that embeds an AVR image and its symbols (image.h).

gen_image.py BOARDS MCU BOARD TARGET IMAGE.bin SYMBOLS.nm > image.c

BOARD is the line of BOARDS: the target itself, or for a test program (a target
named test/NAME, backend/<mcu>/test) the light whose wiring it borrows. A test
program has no UI, and reports only the variables it has.
"""
import re
import sys

UI_VARS = [  # channel, symbol, bytes, signed
    ("dbg.level", "actual_level", 1, 0),
    ("dbg.voltage", "voltage", 1, 0),
    ("dbg.temperature", "temperature", 2, 1),
]


def main():
    boards_file, mcu, board_name, target, bin_file, nm_file = sys.argv[1:]
    test = target.startswith("test/")
    board = None
    for line in open(boards_file):
        f = line.split("#")[0].split()
        if f and f[0] == board_name:
            board = f
            break
    if board is None:
        sys.exit(f"target {board_name} has no line in backend/boards.def")
    _, clock, switch, vbat, divider, slope, pwm = board
    drop = 0
    if vbat.startswith("vcc-"):
        vbat, drop = -1, float(vbat[4:])

    ram, text = {}, {}
    for line in open(nm_file):
        m = re.match(r"([0-9a-f]+) ([a-zA-Z]) (\S+)$", line.strip())
        if not m:
            continue
        addr, kind, name = int(m[1], 16), m[2].lower(), m[3]
        if kind in "bd" and addr >= 0x800000:
            ram[name] = addr & 0xFFFF
        elif kind == "t":
            text[name] = addr

    def need(sym):
        if sym not in ram:
            sys.exit(f"target {target} needs the symbol {sym}, but the image has no variable of that name")
        return ram[sym]

    wanted = [("pwm." + n, s, 2, 0) for n, s in (p.split("=") for p in pwm.split(",") if p != "-")] + UI_VARS
    if test:
        wanted = [w for w in wanted if w[1] in ram]
    names = {}
    for name in sorted(text):
        if name.endswith("_state"):
            names.setdefault(text[name] // 2, name)

    flash = open(bin_file, "rb").read()
    out = ['#include "image.h"', f'const char image_mcu[] = "{mcu}";', "const uint8_t image_flash[] = {"]
    out += [",".join(map(str, flash[i:i + 32])) + "," for i in range(0, len(flash), 32)]
    out += ["};", f"const unsigned image_flash_len = {len(flash)};", "const struct image_var image_vars[] = {"]
    out += [f'{{"{c}", 0x{need(s):x}, {w}, {g}}},' for c, s, w, g in wanted]
    out += ["{0}};", f"const unsigned image_n_vars = {len(wanted)};", "const struct image_state image_states[] = {"]
    out += [f'{{0x{a:x}, "{n}"}},' for a, n in sorted(names.items())]
    state = -1 if test else need("current_state")
    out += ["{0}};", f"const unsigned image_n_states = {len(names)};", f"const int image_state_addr = {state};",
            f"const struct image_board image_board = {{ {clock}, '{switch[0]}', {switch[1:]}, {vbat}, {divider}, {slope}, {drop}, {int(pwm != '-')} }};"]
    print("\n".join(out))


main()
