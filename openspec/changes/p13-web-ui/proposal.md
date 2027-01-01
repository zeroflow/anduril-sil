# Web UI: what it changes in the plant

## Why

The page shows lumens. The recordings know the light in percent only, and published measurements put three
of the lights 8 to 20 % away from the LED models. Design of the page itself:
`docs/superpowers/specs/2027-01-01-web-ui-design.md`; its contract: `docs/web-api.md`.

## What Changes

- A light model can carry an output factor for the reported lumens, and says what its lumens rest on.

## Capabilities

### Modified Capabilities

- `plant-model`: output factor of a light.

## Impact

`plant.lumens` of the Emisar D1 (1.08), the X4 Stellar (1.20) and the Emisar D4v2 FET+1 (0.92). No golden trace
contains it. Heat, currents, firmware inputs and comparisons in percent stay as they are.
