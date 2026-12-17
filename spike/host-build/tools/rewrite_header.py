#!/usr/bin/env python3
"""Rewrite an AVR DFP device header for a host build (spike, design D1 + D2).

D1: every peripheral instance `(*(<T> *) 0xNNNN)` becomes
    `(*(<T> *)(fake_io + 0xNNNN))`. The `_SFR_MEMn(addr)` forms are left as
    they are; the host <avr/sfr_defs.h> resolves them into the same fake_io.
    Every other hex literal is classified and reported, so nothing that could
    be a register address is silently left pointing at low memory.

D2: for every `NAME _SFR_MEMn(addr)` macro whose NAME is `<INSTANCE>_<MEMBER>`
    and whose MEMBER resolves to a (possibly nested) struct member of the
    instance type, emit
        _Static_assert(offsetof(T, path) == addr - base
                       && sizeof(((T *)0)->path) == n/8, "...");
    SFRs that cannot be matched are listed, not guessed.
"""
import argparse
import re
import sys
from collections import Counter

INSTANCE_RE = re.compile(r"\(\*\((\w+)\s*\*\)\s*(0x[0-9A-Fa-f]+)\)")
SFR_RE = re.compile(r"^#define\s+(\w+)\s+_SFR_MEM(8|16|32)\((0x[0-9A-Fa-f]+)\)")
INST_DEF_RE = re.compile(r"^#define\s+(\w+)\s+\(\*\((\w+)\s*\*\)\s*(0x[0-9A-Fa-f]+)\)")
HEX_RE = re.compile(r"0x[0-9A-Fa-f]+")
TYPEDEF_START_RE = re.compile(r"^typedef\s+(struct|union)\s+\w+\s*$")
TYPEDEF_END_RE = re.compile(r"^\}\s*(\w+)\s*;")
MEMBER_RE = re.compile(r"^\s*(\w+)\s+(\w+)\s*(\[\d+\])?\s*;")
WORDREG_RE = re.compile(r"^\s*_(D?)WORDREGISTER\((\w+)\)\s*;")


def strip_comments(text):
    """Remove /* */ and // comments, keeping line structure."""
    text = re.sub(r"/\*.*?\*/", lambda m: "\n" * m.group(0).count("\n"), text, flags=re.S)
    return re.sub(r"//[^\n]*", "", text)


def parse_types(code_lines):
    """Map type name -> list of (member name, member type or None)."""
    types = {}
    cur = None
    for line in code_lines:
        if cur is None:
            if TYPEDEF_START_RE.match(line):
                cur = []
            continue
        m = TYPEDEF_END_RE.match(line)
        if m:
            types[m.group(1)] = cur
            cur = None
            continue
        m = WORDREG_RE.match(line)
        if m:
            name = m.group(2)
            cur.append((name, None))
            parts = ["0", "1", "2", "3"] if m.group(1) else ["L", "H"]
            cur.extend((name + p, None) for p in parts)
            continue
        m = MEMBER_RE.match(line)
        if m and not m.group(3):          # arrays are reserved_N padding
            cur.append((m.group(2), m.group(1)))
    return types


def resolve(types, tname, suffix):
    """Find a member path for SFR suffix in type tname, e.g. SINGLE_CTRLA."""
    for name, mtype in types.get(tname, []):
        if suffix == name:
            return name
        if mtype in types and suffix.startswith(name + "_"):
            sub = resolve(types, mtype, suffix[len(name) + 1:])
            if sub:
                return name + "." + sub
    return None


def classify_literal(line):
    """Why an unrewritten hex literal is not a register access."""
    s = line.strip()
    if "_SFR_MEM" in s:
        return "sfr-macro (resolved by host sfr_defs.h)"
    if re.match(r"^\w+\s*=\s*0x", s) or re.search(r"_g[cv]\s*=", s):
        return "enum value (group configuration / key)"
    m = re.match(r"^#\s*define\s+(\w+)", s)
    if m:
        name = m.group(1)
        if re.search(r"_(bm|gm|bp|gc)$", name):
            return "bit mask / position"
        if re.search(r"_(START|END|SIZE|PAGE_SIZE)$", name):
            return "memory map constant (not dereferenced by Anduril)"
        if re.search(r"^SIGNATURE_\d$", name):
            return "device signature byte (value, not address)"
        if re.search(r"^SLEEP_MODE_", name):
            return "sleep mode value (SLPCTRL.SMODE field)"
        if re.search(r"_DEFAULT$", name):
            return "fuse / lockbit default value"
        return "other #define: " + name
    return "unclassified: " + s[:80]


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("header")
    ap.add_argument("--out-header", required=True)
    ap.add_argument("--out-asserts", required=True)
    ap.add_argument("--report", required=True)
    a = ap.parse_args()

    raw = open(a.header, encoding="utf-8").read()
    raw_lines = raw.split("\n")
    code_lines = strip_comments(raw).split("\n")

    # ---- D1: rewrite instance casts
    out_lines = []
    rewritten = 0
    instances = []                      # (name, type, base)
    leftover = Counter()                # classification -> count
    leftover_examples = {}
    for raw_line, code in zip(raw_lines, code_lines):
        m = INST_DEF_RE.match(code)
        if m:
            instances.append((m.group(1), m.group(2), int(m.group(3), 16)))
        new, n = INSTANCE_RE.subn(lambda m: "(*(%s *)(fake_io + %s))" % (m.group(1), m.group(2)), raw_line)
        rewritten += n
        out_lines.append(new)
        if n == 0 and HEX_RE.search(code):
            why = classify_literal(code)
            leftover[why] += 1
            leftover_examples.setdefault(why, code.strip()[:100])

    banner = ("/* GENERATED by spike/host-build/tools/rewrite_header.py from\n"
              " * %s\n * Instance casts point into fake_io[] (design D1). Do not edit. */\n" % a.header)
    with open(a.out_header, "w", encoding="utf-8") as f:
        f.write(banner + "\n".join(out_lines))

    # ---- D2: layout asserts
    types = parse_types(code_lines)
    by_name = sorted(instances, key=lambda i: -len(i[0]))
    asserts, unmatched = [], []
    for code in code_lines:
        m = SFR_RE.match(code)
        if not m:
            continue
        name, bits, addr = m.group(1), int(m.group(2)), int(m.group(3), 16)
        path = None
        for iname, itype, base in by_name:
            if name.startswith(iname + "_") and addr >= base:
                path = resolve(types, itype, name[len(iname) + 1:])
                if path:
                    asserts.append((name, itype, path, addr, base, bits))
                    break
        if not path:
            unmatched.append((name, addr))

    seen = set()
    with open(a.out_asserts, "w", encoding="utf-8") as f:
        f.write("/* GENERATED by rewrite_header.py: struct form == SFR form (design D2) */\n")
        f.write("#include <stddef.h>\n#include <avr/io.h>\n\n")
        for name, itype, path, addr, base, bits in asserts:
            if name in seen:            # the DFP defines VPORTA_DIR twice
                continue
            seen.add(name)
            f.write("_Static_assert(offsetof(%s, %s) == 0x%04X - 0x%04X && "
                    "sizeof(((%s *)0)->%s) == %d, \"%s\");\n"
                    % (itype, path, addr, base, itype, path, bits // 8, name))

    with open(a.report, "w", encoding="utf-8") as f:
        f.write("instance casts rewritten: %d (instances: %d)\n" % (rewritten, len(instances)))
        f.write("struct/SFR pairs asserted: %d\n" % len(seen))
        f.write("unmatched SFR macros: %d\n" % len(unmatched))
        for name, addr in unmatched:
            f.write("  unmatched 0x%04X %s\n" % (addr, name))
        f.write("hex literals not rewritten, by class:\n")
        for why, n in sorted(leftover.items(), key=lambda kv: -kv[1]):
            f.write("  %5d  %s   e.g. %s\n" % (n, why, leftover_examples[why]))
    print(open(a.report).read(), end="")
    if any(k.startswith("unclassified") or k.startswith("other #define") for k in leftover):
        print("WARNING: unexplained hex literals left in header", file=sys.stderr)


if __name__ == "__main__":
    main()
