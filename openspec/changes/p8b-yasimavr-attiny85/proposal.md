# Proposal

## Why

Many lights with Anduril have an attiny85, and the bench cannot run one. P8
prepared this change. The user also wants to look at simavr again afterwards, and
a second chip in both emulators gives the numbers for that.

Throwaway experiments while planning showed:

- The unmodified image of the Emisar D4S runs in simavr, with state readout. Ten
  scenarios adapted from the D4K pass every check that applies to this light.
- They pass only after two corrections. **simavr does not re-time the watchdog
  when its period changes**, so short presses are lost, and our simavr program
  loses the release of a button on the port of the PWM outputs.
- **Neither emulator models one ADC rule of this chip**: a conversion after a
  change of the reference takes 25 clocks instead of 13. Comparing the emulators
  cannot show that. Only the datasheet does.

## What Changes

- **New target `hank/emisar-d4s`** (attiny85, model 0131): one image for both
  emulators. simavr is the proposed default, yasimavr the second.
- **attiny85 in simavr:** the bench program gets a table per chip, and two patches.
- **attiny85 in yasimavr:** a chip description, and corrections for the ADC rule
  and the clock unlock. Only what the D4S uses; everything else ends the run.
- **Shared test programs** for the attiny85, each with the datasheet's value.
- **D4S light model, suite with 8 goldens, one replay.** The goldens are recorded
  once, after the user's OK.
- **The build takes exactly the target it is asked for.** Today it would build the
  D4S V2 with another chip.
- **CI:** two suite entries and one comparison entry.
- **A report for the decision on simavr**, against criteria fixed here.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `avr-emulator-backend`: the attiny85 in both emulators.
- `host-firmware-build`: the attiny85 has two emulators; exact target.
- `asil-cli`: default emulator of the D4S.
- `backend-comparison`: the D4S is compared.
- `sil-suite`: suite for the D4S.
- `bug-replays`: replay on the attiny85.
- `plant-library`: D4S light model.
- `plant-model`: protections act on the D4S plant.
- `sil-ci`: entries for the D4S.

## Impact

- **anduril-sil:** `backend/simavr/`, `backend/yasimavr/`, `backend/boards.def`,
  `backend/avr-image.sh`, `backend/attiny85/test/`, `bin/build-fw.sh`,
  `internal/lifecycle`, `plant/lights/`, `suite/hank/emisar-d4s/`, e2e tests, the
  workflow, README.
- **Fork:** no change and no push.
- **Results that change:** none for the D4K, D3AA and X4. A changed trace there is
  a reason to stop and ask.
- **Size:** about 1,900 new lines without scenarios and goldens (design, D9). No
  new dependencies.
- **Out of scope:** removing simavr; other attiny85 lights, timer 1 and its PLL;
  the D4S V2 (attiny1634); a host build for the chip; checks for the single aux
  LED; changes to Anduril or the fork; anything towards upstream projects.
