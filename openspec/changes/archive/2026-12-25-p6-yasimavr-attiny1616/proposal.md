# Proposal

## Why

The X4 Stellar runs only as a host build, which hides 16-bit overflows and
charges no time for interrupts: it blinks about 16 % too fast. The spike
`docs/spikes/yasimavr-x4.md` ran the unmodified AVR image of the X4 in
yasimavr. This change makes that a permanent backend, so that the emulator
is the reference and the host build the fast check, and measures how far
the two are apart.

## What Changes

- **yasimavr as a permanent backend for `fireflies/lume-x1/attiny1616`.**
  Upstream commit pinned in a lock file, our fixes as patch files, one
  build script, no fork. The host build of the same target stays.
- **A backend choice.** `asil up`, `run` and `check` take
  `--backend host|avr`. Without it, everything behaves as before.
- **Emulator timing corrected first.** Planning found that yasimavr counts
  instruction cycles of the older AVR core and none for entering an
  interrupt. This becomes a sixth patch, before anything is recorded.
- **Own goldens for the AVR backend of the X4,** with a time tolerance.
- **ADC interrupt time in the host build.** The fork charges the cycles of
  the ADC interrupt to busy delays, for both MCU families, and corrects the
  attiny1616's conversion time (13 ADC clocks per sample, not 15).
  **All 14 host goldens of the X4 and the D3AA are recorded again.**
- **A sleep voltage replay that also works on AVR code.** The current one
  shows its bug only on a CPU that needs no time.
- **`asil compare`:** runs a target's scenarios on both backends and fails
  when they differ by more than fixed tolerances. Runs in CI for the X4.
- **The stepped ramp joins the X4 suite,** and with it **the 16-bit canary
  on one light:** the X4's host build must not notice
  it, the X4's AVR image must.
- **Upstream drafts** for the yasimavr fixes. Nothing is posted.

## Capabilities

### New Capabilities

- `backend-comparison`: runs one target on the host build and in the
  emulator and checks that both behave the same within fixed tolerances.

### Modified Capabilities

- `avr-emulator-backend`: attiny1616 in yasimavr; instruction and interrupt
  timing of the newer core; the executable may use files of its build
  directory.
- `host-firmware-build`: a target can have two backends.
- `mcu-runtime`: ADC interrupt time; attiny1616 conversion time.
- `golden-traces`: goldens per backend.
- `bug-replays`: new sleep voltage replay; replays run on each backend.
- `sil-suite`: backend settings in the manifest; X4 suite on both backends.
- `sil-ci`: yasimavr sources and build, two new job entries.
- `asil-cli`: `--backend`, `asil compare`.
- `asil-instance`: `--backend` at `asil up`.

## Impact

- **anduril-sil:** new `backend/yasimavr/`, `yasimavr.lock`,
  `internal/compare`; changes in `bin/build-fw.sh`,
  `internal/{cli,lifecycle,suite,fwtest}`, `suite/`, the workflow, README,
  phase table. `spike/yasimavr-x4/` is removed once its content has moved.
- **Fork (`sil-host`):** `arch/host` only; the AVR image stays identical.
  `anduril.lock` moves to the new commit, which must be public before CI
  can pass. Pushing it needs the maintainer's OK.
- **Results that change:** the 7 X4 and 7 D3AA host goldens (times; same
  values in a planning probe, apart from the cut-off end of one X4
  scenario) and the timing in `docs/hardware-checks/x4-stellar.md`.
  The D4K does not change.
- **New dependencies, AVR backend of the X4 only:** Python 3 with venv,
  g++, libelf headers, and from PyPI sip, setuptools, wheel, PyYAML and
  pyvcd, pinned by hash.
- **Out of scope:** the D3AA in yasimavr (P7), attiny1634 and attiny85 in
  yasimavr and the decision about simavr (P8), a public yasimavr fork,
  posting anything upstream.
