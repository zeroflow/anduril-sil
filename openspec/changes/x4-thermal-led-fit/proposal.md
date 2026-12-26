# Proposal

## Why

The bench predicts a wrong turbo curve for the X4 Stellar: constant for 30 s,
then a steep drop. A light and temperature measurement of the real light
(2026-12-26) now exists, and the plant's thermal and LED values, so far
estimates, can be fitted to it.

## What Changes

- LED models can give a flux loss per kelvin of head temperature (optional).
- Light models can give a second heat store behind the head, the body with
  the cell (optional).
- The X4 Stellar uses both, with fitted thermal values, and its LED gets a
  flux curve whose shape is measured from 0.8 to 2.4 A.
- The measurement goes into the repo, with a repeatable check of the bench
  against it.
- `docs/hardware-checks/x4-stellar.md` gets the result, the disturbance of the
  first 25 s, new predictions, and what is measured and what is estimated.

Models without the new keys give byte-identical results (D3AA, D4K).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `plant-model`: flux loss with head temperature, body heat store, agreement of
  the X4 Stellar with its measurement.
- `plant-library`: the optional model keys and their validation.

## Impact

`internal/plant`, `plant/lights/x4-stellar.toml`, `plant/leds/ffl351a.toml`,
`plant/README.md`, `e2e/`, `docs/hardware-checks/`. No firmware change, no
change of invariants, tolerances or `asil compare`.
