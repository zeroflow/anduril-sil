# Proposal

## Why

A real Emisar D4v2 is to be measured and possibly flashed. The simulated bench does not
run its firmware (`hank/emisar-d4v2`, attiny1634, model 0113) yet.

A throwaway trial while planning showed:

- The unmodified image boots and runs in both emulators, after three small
  additions. With the D4K's twelve scenarios, both emulators then agree to
  within 0.1 ms.
- **The D4v2 uses two features of the attiny1634 that the D4K does not**: it
  measures the battery through its own supply voltage, and it changes the period
  of timer 1 while it runs. yasimavr has both. simavr has neither, and reacts
  with a wrong voltage and with level changes that come too late.
- **The name "D4v2" covers several drivers.** Target 0113 fits only the oldest
  one, FET+1. The shop currently sells others. Which one the light has must be
  settled before anything is flashed.

## What Changes

- **New target `hank/emisar-d4v2`**: board line, light model, suite with 8
  goldens, one known issue, two replays, comparison of the emulators.
- **Battery by supply voltage on the attiny1634**, in both emulator programs.
- **simavr:** two patches (reference channel of the ADC, timer 1 with a variable
  period), each with a test program against the datasheet.
- **Plant:** a PWM channel can name the register that holds its period.
- **CI:** one suite entry and one comparison entry.
- **A procedure for the real light** (`docs/hardware-checks/d4v2.md` in this change):
  identify, back up, measure, and only then flash.
- **After the measurement:** the light model is fitted to it, as for the X4 Stellar.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `avr-emulator-backend`: battery by supply voltage and variable timer period on the attiny1634.
- `plant-model`: duty relative to a period register; protections on the D4v2; the model follows its measurement.
- `plant-library`: D4v2 light model.
- `sil-suite`: suite for the D4v2.
- `bug-replays`: two replays on the D4v2.
- `backend-comparison`: the D4v2 is compared.
- `sil-ci`: entries for the D4v2.

## Impact

- **anduril-sil:** `backend/`, `internal/plant`, `plant/lights/`,
  `suite/hank/emisar-d4v2/`, e2e tests, the workflow, README, `docs/hardware-checks/`.
- **Fork:** no change and no push.
- **Results that change:** none for the other lights. In the trial the D4K suite
  passed with its goldens in yasimavr, and its comparison stayed as documented. A
  changed trace is a reason to stop and ask.
- **Size:** about 1,000 new lines before the measurement and 350 after it, plus
  about 350 lines of scenarios and 5,000 to 7,000 of goldens (design, D9). No new
  dependencies.
- **Out of scope:** the variants 0114 and 0115, D4v2 lights with a linear, boost or
  two-channel driver (design, D2), a host build for the attiny1634, changes to
  Anduril, anything towards upstream projects.
