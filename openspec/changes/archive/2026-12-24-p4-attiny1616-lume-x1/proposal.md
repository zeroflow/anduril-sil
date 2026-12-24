# Proposal

## Why

The bench covers one MCU family (avr32dd20) through one light. Anduril
bugs are often specific to a family: upstream broke sleep voltage
measurement on the attiny1616 only. P4 adds the attiny1616 through
`fireflies/lume-x1/attiny1616` (model 0461, FireflyLite X4 Stellar), a
light the maintainer owns, so that bench results can later be compared
with real hardware.

## What Changes

- **attiny1616 MCU model in the fork.** Clock, ports A to C, PIT, 10-bit
  ADC, DAC and shared reference register, TCA0/TCB0, watchdog reset. The
  parts shared with the avr32dd20 are factored out. D3AA traces stay
  byte-identical.
- **Host build per MCU family.** The build picks the device header, model
  and defines from the target's `arch` file. No Anduril source changes.
- **Battery sensing through the internal reference.** The 0461 measures
  its supply by converting a 1.5 V reference against VDD. The board table
  gets this third kind, including the board's calibration.
- **Plant model of the X4 Stellar.** Three UDR current paths, four LEDs in
  2S2P, a 21700 cell. LED strings can be parallel. One new LED model
  (FFL351A).
- **New invariant: sleep voltage.** While the light sleeps and shows the
  voltage colour, the colour must follow a real voltage change.
- **Suite for 0461.** Same scenarios and invariants as the D3AA, with its
  own goldens, plus a sleep voltage scenario.
- **Two replays on 0461.** The "broke sleep voltage measurement on
  attiny1616 (oops)" bug, and the aux colour chatter canary.
- **CI.** The suite job gets a second matrix entry.
- **Hardware comparison sheet.** A short list of bench predictions for the
  maintainer to check on the real X4 Stellar. It is not a gate.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `mcu-runtime`: attiny1616 family; battery sensing through the internal
  reference; watchdog reset.
- `host-firmware-build`: MCU family chosen per target.
- `plant-library`: parallel LED strings; X4 Stellar light model.
- `plant-model`: driver current for the three UDR paths.
- `sil-invariants`: sleep voltage invariant.
- `bug-replays`: replays on the attiny1616.
- `sil-suite`: suite for 0461.
- `sil-ci`: matrix entry for 0461.

## Impact

- **Fork (`sil-host`):** `arch/host/` and `bin/build-host.sh` only. New
  pushes to gitea and the public GitHub fork are maintainer checkpoints.
- **anduril-sil:** `bin/build-fw.sh`, `internal/plant`,
  `internal/invariant`, `internal/golden`, `internal/suite`, new data under
  `plant/` and `suite/`, `anduril.lock`, the workflow, README.
- **Dependencies:** the attiny1616 DFP next to the AVR-Dx DFP. CI already
  installs both through `./make dfp`.
- **Out of scope:** the attiny1634 (P5), other attiny1616 targets (P6),
  powerbank and charging hardware, the avr32dd20 Lume X1 (0462/0463).
