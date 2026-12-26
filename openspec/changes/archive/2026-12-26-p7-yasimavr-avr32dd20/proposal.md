# Proposal

## Why

The Emisar D3AA runs only as a host build, and nothing independent has ever
confirmed its times: P6 took them from a datasheet and from counting
instructions. The host build also hides 16-bit overflows. yasimavr has no
chip of the AVR-DD family, so this change adds the avr32dd20 to it and makes
the D3AA's unmodified AVR image a second backend, as P6 did for the X4 Stellar.

A throwaway probe while planning ran the D3AA image in yasimavr with a few
hacked registers: all 10 suite scenarios ran to their end. It confirmed the
ADC interrupt time and conversion rate of the host build, and showed two host
errors (see What Changes).

## What Changes

- **The avr32dd20 in yasimavr:** a chip description, new models for clock,
  EEPROM controller and ADC, and smaller variants of DAC, reference,
  calibration and fuse data. Only what the D3AA firmware uses; everything else
  ends the run with a message.
- **`--backend avr` for `hank/emisar-d3aa`.** The default stays `host`.
- **The backend code takes its chip data from a table** instead of constants
  for the attiny1616. P8 will need the same.
- **A feasibility gate first:** boot, tick and blink before the rest is built.
- **AVR goldens, replays and known issue for the D3AA,** and two scenarios the
  X4 already has: stepped ramp (with the 16-bit canary) and sleep voltage.
- **`asil compare` for the D3AA,** in CI, with the time tolerances of P6.
- **Three host errors corrected,** each after the user's OK:
  - The boot load test runs twice as fast as on the chip, because the host
    charges no time for the code between two measurements.
  - Two timer registers start at 0 instead of 0xFF.
  - Without noise the ADC keeps fractions of a step (found by the comparison).
  **All 7 D3AA host goldens are recorded again.**
- **Upstream drafts** for the chip support. Nothing is posted.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `avr-emulator-backend`: the avr32dd20 and the D3AA; unmodelled features end
  the run.
- `host-firmware-build`: the avr32dd20 has two backends.
- `mcu-runtime`: code time in the boot load test; timer reset values; D3AA
  numbers for interrupt and EEPROM time.
- `backend-comparison`: the D3AA is compared.
- `sil-suite`: D3AA suite on both backends, two more scenarios.
- `bug-replays`: the D3AA's replays run on each backend.
- `sil-ci`: a suite entry and a comparison entry for the D3AA's AVR image.
- `asil-cli`: `--backend avr` works for the D3AA.

## Impact

- **anduril-sil:** `backend/yasimavr/` (patches 0009 to 0013, chip table,
  test programs), `bin/build-fw.sh`, `suite/hank/emisar-d3aa/`, e2e tests, the
  workflow, README, phase table, `docs/upstream/`.
- **Fork (`sil-host`):** `arch/host`, and one hook in the D3AA's `hwdef.c` that
  is empty outside the host build. The AVR image stays identical. The lock
  commit must be public before CI can pass; pushing needs the user's OK.
- **Results that change:** the 7 D3AA host goldens; `lockout-4c` also because
  its clicks move. X4 and D4K results do not change.
- **No new dependencies.** About 2,200 lines of new emulator code.
- **Out of scope:** attiny1634 and attiny85 in yasimavr and the decision about
  simavr (P8), breadth (P9), the fuzzer (P10), other AVR-DD chips and lights,
  a yasimavr fork, posting anything.
