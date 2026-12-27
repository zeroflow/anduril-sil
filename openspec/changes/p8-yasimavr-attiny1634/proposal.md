# Proposal

## Why

The bench uses two AVR emulators: yasimavr for the X4 Stellar and the D3AA,
simavr for the D4K. One is enough in the long run, and the user chose
yasimavr. But yasimavr has no attiny1634, practically one maintainer, and
nobody has compared it with another emulator. This change adds the chip, runs
the D4K's unmodified image in both emulators, and gives the user the numbers
to decide whether simavr can go.

A throwaway probe while planning showed that the comparison pays off at once:

- The D4K image boots in yasimavr with a rough chip description, and wakes
  every 128 ms in standby, as the firmware asks. **In simavr it wakes every
  16 ms.** simavr ignores the watchdog period on this chip, so our D4K goldens
  hold wrong aux and sleep times.
- yasimavr's older AVR generation has faults of its own. Its attiny84 stops at
  the first interrupt.

## What Changes

- **The attiny1634 in yasimavr:** chip description, and corrections to the
  watchdog, ADC, clock, port, interrupt and instruction models of the older
  generation. Only what the D4K uses; everything else ends the run.
- **`--backend simavr` and `--backend yasimavr` for the D4K.** `avr` stays
  simavr; the user confirmed that on 2026-12-27.
- **`asil compare` takes any two backends of a target.** For the D4K it
  compares the two emulators, with tighter limits than host against AVR.
- **The same test programs on both emulators,** each with the datasheet's value.
- **simavr's watchdog error corrected** with a third patch, and two more that
  the comparison asked for: TOV0 after a write of 0 to TCNT0, and the time an
  EEPROM write takes. **D4K goldens change**, after the user's OK, also because
  presses move off the firmware's ticks.
- **One X4 golden changes**: yasimavr's timer queue was out of order after a clock
  change.
- **3C from off in the Simple UI** measured on both emulators over a range of
  click timings.
- **A decision report** against fixed criteria. The user decided
  on 2026-12-27 to keep both emulators.
- **Upstream drafts** for yasimavr and simavr. Nothing is posted.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `avr-emulator-backend`: the attiny1634 in yasimavr; timing of the classic
  core; watchdog period; shared test programs.
- `backend-comparison`: two emulators as sides; the arbiter for differences.
- `asil-cli`: backend names, `--backends` for `compare`.
- `host-firmware-build`: the attiny1634 has two emulators.
- `sil-suite`: D4K suite on both emulators.
- `bug-replays`: the D4K's replays run on each emulator.
- `sil-ci`: a comparison entry for the D4K.

## Impact

- **anduril-sil:** `backend/yasimavr/` (patches from 0014, chip table, bus
  code), `backend/simavr/patches/`, `bin/build-fw.sh`, `internal/compare`,
  `internal/cli`, `internal/suite`, `suite/hank/emisar-d4k-3ch/`, e2e tests,
  the workflow, README, `docs/`.
- **Fork:** no change and no push. The D4K's board data stays in this repo.
- **Results that change:** the D4K goldens, and one X4 golden
  (`golden-avr/aux-config-7c`, 31 ms). Nothing else of the X4 and the D3AA.
- **No new dependencies.** About 1,800 lines of new code.
- **Out of scope:** removing simavr; the attiny85, which becomes a change of its
  own (`p8b-yasimavr-attiny85`, prepared in the design, D10); a host build for
  either chip; fixing Anduril; posting anything.
