# Proposal

## Why

The bench has no light with a boost driver of the attiny1634 generation. A real light
that reports model 0273 (`hank/noctigon-dm11/boost`) can be measured, so its light model
can be checked and not only guessed.

A throwaway trial while planning showed:

- **The unmodified image boots and runs in both emulators.** They need no change: one
  board line, and a build script that finds the chip of a target in a subdirectory.
- With the D4v2's twelve scenarios the emulators agree to within 0.1 ms.
- **The plant needs no new code to start with.** The existing boost driver type
  describes this light with data alone.
- The release r2026-12-11 of this target is byte-identical to a build of the lock commit
  with the same version text. A light with that release need not be flashed.

## What Changes

- **New target `hank/noctigon-dm11/boost`**: board line, light model, suite with 8
  goldens, one known issue, two replays, comparison of the emulators.
- **Build script:** a target in a subdirectory takes the chip from its parent directory.
- **New LED file** for the Nichia 519A up to 3 A. The existing one stays as it is.
- **Tests:** the overflow flag at a write to the counter of timer 1, the mean of the
  dithered PWM, readings in both emulators.
- **CI:** one suite entry and one comparison entry.
- **A measurement page** for a real light, without flashing.
- **After the measurement:** the light model is fitted to it, and one turbo recording
  that was not used for the fit checks it.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `host-firmware-build`: targets in a subdirectory.
- `avr-emulator-backend`: overflow flag of timer 1 at a counter write, dithered mean and readings of this light.
- `plant-model`: boost driver whose level is a PWM; protections; the model follows its measurement.
- `plant-library`: light model and LED model.
- `sil-suite`: suite for this light.
- `bug-replays`: two replays on this light.
- `backend-comparison`: this light is compared.
- `sil-ci`: entries for this light.

## Impact

- **anduril-sil:** `bin/build-fw.sh`, `backend/boards.def`, `backend/attiny1634/test/`,
  `plant/`, `suite/`, e2e tests, the workflow, README, `docs/hardware-checks/`.
- **Fork:** no change and no push.
- **Results that change:** none for the other lights. A changed trace is a reason to
  stop and ask.
- **Size:** about 550 lines before the measurement and 300 after it, plus 280 lines of
  scenarios and 4,000 of goldens (design, D8). No new dependencies.
- **Out of scope:** the other targets of this light family, the Lume X1 boost driver
  (avr32dd20, other targets), a host build for the attiny1634, a soft start of the
  converter, changes to Anduril, anything towards upstream projects.
