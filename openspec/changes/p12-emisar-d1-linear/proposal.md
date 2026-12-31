# Proposal

## Why

The bench has no light whose only driver is a linear regulator that has to carry a large
current. A real Emisar D1 with this driver (Anduril model 0125) and one SFT-40 can be
measured, so its light model can be checked and not only guessed.

## What Changes

- **New target `hank/emisar-d1v2/nofet`**: board line, light model, suite with twelve scenarios,
  one known issue, two replays, comparison of the emulators. No emulator change.
- **New LED file** for the Luminus SFT-40 6500 K, up to 9 A.
- **New optional plant key `r_tube_ohm`**: resistance between cell and LED outside the driver
  board, for a regulated channel. The D1 uses it (design, D4).
- **New optional plant key `sensor_delay_s`**: the time constant with which the MCU's temperature sensor follows
  the driver board. The D1 uses it, no other light does.
- **CI:** one suite entry and one comparison entry.
- **A measurement page** with a switch-off rule and a prediction that was committed before any
  recording was opened.
- **After the measurement:** the model is fitted, and one turbo recording that was not used for
  the fit checks it.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `avr-emulator-backend`: outputs and readings of this light.
- `plant-model`: linear driver of this light; resistance outside the driver board; protections; the
  model follows its measurement.
- `plant-library`: light model and LED model.
- `sil-suite`: suite for this light.
- `bug-replays`: two replays on this light.
- `backend-comparison`: this light is compared.
- `sil-ci`: entries for this light.

## Impact

- **anduril-sil:** `backend/boards.def`, `internal/plant/`, `plant/`, `suite/`, e2e tests, the
  workflow, README, `docs/hardware-checks/`.
- **Fork:** no change and no push.
- **Results that change:** none for the other lights. A changed trace is a reason to stop and ask.
- **Out of scope:** the D1 with other drivers, a host build for the attiny1634, the op-amp's offset
  at the lowest levels, changes to Anduril.
