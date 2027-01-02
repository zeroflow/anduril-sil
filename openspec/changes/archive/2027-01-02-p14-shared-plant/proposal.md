# Proposal

## Why

The bench should also run completely in a browser: a link, no server, no installation, with official firmware or
an own `.hex`. A throwaway spike did this for one light (Emisar D1): real time with a reserve of 22x in turbo on a
desktop PC and 11x on a 2025 mid-range Android phone, 211 KB compressed.

It needed a second copy of the plant (cell, LED, driver, heat) in C++. Two copies drift apart, so the first step is
one plant for both. The whole idea is too large for one change. This is the first of three; `design.md`, "The way
to the page", has the others.

Measured while planning (design, "Measurements"):

- **A C++ plant gives the Go plant's numbers to the last bit**, natively and as WebAssembly, for all seven lights,
  if it brings its own `exp`. With the C library's `exp` the last bits of the state differ now and then, but no
  reported value did.
- **No golden changes.** With the C++ plant in `asil`, all 106 suite traces are byte-identical.
- **All four chips run without Python**: 27 of 27 traces are byte-identical to the backend's.

## What Changes

Two steps, each merged alone.

1. **One plant, in C++.** It replaces the Go physics behind the same Go API; `asil` calls it in its own process
   (cgo). Model files, their checks and everything else stay in Go. **Building `asil` then needs a C++ compiler**,
   which the bench's prerequisites already include.
2. **The browser core, without a page.** yasimavr, `bus.cpp` and the plant as one WebAssembly module per chip, run
   in Node. A CI job of its own compares it with `asil` for every light and every suite scenario.

Step 1 gives steadier numbers: today the plant's last bits depend on whether the CPU has fused multiply-add.
Step 2 gives proof that the browser will show what `asil` shows. Neither shows the user anything new; the page is
the next change.

## Capabilities

### New Capabilities

- `browser-core`: emulator and plant as WebAssembly, and its agreement with `asil`.

### Modified Capabilities

- `plant-model`: one implementation, and numbers that do not depend on the machine.
- `sil-ci`: a job for the browser core.

## Impact

- **Code:** `internal/plant` (physics out, C++ and a thin Go layer in), new `browser/`, a small seam in
  `backend/yasimavr/bus.cpp`, the workflow, README.
- **Results that change:** none. A changed trace, golden or verdict is a reason to stop and ask.
- **Fork, simavr, host build, suites, goldens, `asil` commands:** no change.

## Left out

- The page, firmware loading, settings, backups, publishing: the next two changes.
- A port of suites, goldens, compare or CLI. `asil` stays the reference.
- simavr and the host build in the browser.
- Lights without a plant model.
