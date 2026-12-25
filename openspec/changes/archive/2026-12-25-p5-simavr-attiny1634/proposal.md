# Proposal

## Why

The bench compiles Anduril for x86, where `int` has 32 bits instead of 16.
The spike `spike/avr-emulator` showed that a 16-bit overflow in the ramp
code is invisible there and obvious on AVR code. ToyKeeper trusts only tests
that run AVR code and points to upstream PR #148 (simavr) for them. P5 needs
the attiny1634 anyway, and simavr already has that chip.

## What Changes

- **Second firmware backend: simavr.** Targets with an attiny1634 run as
  the unmodified AVR image in simavr, behind the same sim-bus. `asil`
  commands and scenario files work the same way. The two existing
  targets stay on the host build.
- **simavr pinned by commit, our fixes as patch files.** No fork. The first
  patch corrects the overflow rate of phase-correct 8-bit PWM. The backend
  adds the clock prescaler, which simavr ignores.
- **Representative light: `hank/emisar-d4k-3ch` (model 0151).** It is the
  light that PR #148 tests, so results can be compared with upstream's.
- **Plant model for linear drivers.** Several PWM-controlled current
  channels without a boost converter, and a light model of the D4K.
- **New invariant: thermal regulation.** A hot light must come down to a
  given temperature.
- **Suite for the D4K,** with goldens that tolerate small time shifts,
  because every code change moves the timing of real AVR code.
- **Replays on the D4K.** "Fixed KR4 thermal regulation" (re-created) and
  the aux colour chatter canary. The 16-bit overflow becomes an end-to-end
  test.
- **CI.** A third matrix entry, and the AVR toolchain for it.
- **Upstream drafts.** The fixes for simavr and for the voltage and
  temperature models of PR #148, as patches with a short text. Posting
  them is the maintainer's decision.

## Capabilities

### New Capabilities

- `avr-emulator-backend`: runs an unmodified AVR firmware image in an
  emulator as a firmware process on the sim-bus.

### Modified Capabilities

- `host-firmware-build`: the MCU family selects the backend; the attiny1634
  is no longer refused.
- `sim-bus-lockstep`: channel for the duty of a dithered PWM output.
- `golden-traces`: time tolerance per target; more excluded registers.
- `plant-library`: light models without a boost converter; D4K light model.
- `plant-model`: driver current of linear PWM channels.
- `sil-invariants`: thermal regulation invariant.
- `bug-replays`: replays on the attiny1634.
- `sil-suite`: suite for the D4K.
- `sil-ci`: simavr sources, AVR toolchain, matrix entry for the D4K.

## Impact

- **anduril-sil:** new `backend/simavr/`, `simavr.lock`,
  `bin/build-fw.sh`, `internal/{plant,invariant,golden,suite}`, new data
  under `plant/` and `suite/`, the workflow, README. The spike directory is
  removed once its content has moved.
- **Fork:** no change. The lock commit stays.
- **Dependencies:** simavr (GPL-3.0, built from source, no libelf), avr-gcc
  and avr-libc for the D4K target.
- **Out of scope:** yasimavr for the attiny1616 and avr32dd20 (own spike
  afterwards), the attiny85 and other attiny1634 lights (P6), a public
  simavr fork, posting anything upstream.
