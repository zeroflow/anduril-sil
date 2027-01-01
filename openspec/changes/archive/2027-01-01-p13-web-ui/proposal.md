# Optional web UI

## Why

Operating a simulated light took `asil press`, `asil set` and `asil watch` in a terminal, and plots made by hand.
The page shows lumens, too. The recordings know the light in percent only, and published measurements put three
of the lights 8 to 20 % away from the LED models. Design of the page itself:
`docs/superpowers/specs/2027-01-01-web-ui-design.md`; its contract: `docs/web-api.md`.

## What Changes

- `asil up --web` serves a page for the running light; off by default, local unless `--listen` is given, no login.
- New commands: `cell`, `tailcap`, `pause`, `resume`, `speed`, `light`, `live`, `history`, `catalog`, `recording`.
- A light model can carry an output factor for the reported lumens, and says what its lumens rest on.
- CI runs the browser tests of the page, and the job `test` needs them.
- Three things change for instances without `--web`, all intended:
  - The log line about a backend that is slower than the speed asked for comes at most once a minute, not at
    every tick, and says that sim time runs at the backend's pace.
  - The error text of `step` in real time names `asil pause` as the second way, since `step` works while paused.
    The code stays `wrong_mode`.
  - A `press` or `step` in manual mode whose caller goes away (Ctrl-C, a closed connection) stops advancing time
    at the next grant; it used to run to its end, up to 24 h of sim time, and nothing could stop it.

## Capabilities

### New Capabilities

- `web-ui`: the web server, its limits, and what the page can do to the light.

### Modified Capabilities

- `asil-instance`: one EEPROM per light with `--web`; `--fresh-eeprom` erases no other light's.
- `asil-sim-control`: pause, resume and speed at run time; `step` while paused.
- `plant-model`: output factor of a light.
- `sil-ci`: a job for the browser tests.

## Impact

`plant.lumens` of the Emisar D1 (1.08), the X4 Stellar (1.20) and the Emisar D4v2 FET+1 (0.92). No golden trace
contains it. Heat, currents, firmware inputs and comparisons in percent stay as they are.
