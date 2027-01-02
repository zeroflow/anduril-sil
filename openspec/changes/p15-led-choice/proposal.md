# Proposal

Approved by the maintainer on 2027-01-02, all three steps. What was decided is in design.md, "Decided".

## Why

Every light of the bench has exactly one LED type, while its cell can be chosen. Most of these lights are sold with a
choice of LEDs, and the LED decides light, heat and, behind a FET, the current. The LED becomes a choice per light, in
`asil` and on both pages.

## What Changes

Each step is merged on its own.

- **Step 1, choice in `asil` (medium):** data format for LEDs and for what a light can take, `--led`, `plant.led` in
  scenarios, `asil light --led`, LED in state and catalogue, refusal of LEDs that the driver cannot run. One new LED
  (519A from its datasheet) proves the path.
- **Step 2, the LEDs (medium):** SST-20 6500K, SFT-25R, W1 (CSLNM1.TG), XHP70.3 HI, SFT-40 and FFL351A. Every light offers
  those it can run; the XHP70.3 HI (6 V) waits for the first light that can. Values come from datasheets; above their range from published tests, marked as such.
- **Step 3, both pages (medium):** LED selector, where the numbers come from, and a mark when the current leaves the
  rated or the tested range. CI compares `asil` and the browser core with other LEDs too.

Nothing changes for a light with its own LED: same numbers, same traces, same goldens.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `plant-library`: LED files say what they are and where each part comes from; lights say what they take.
- `plant-model`: which values of a light hold with another LED.
- `asil-instance`: LED at start, in the state, and changed in a running instance; LED in scenario files.
- `web-ui`: LED selector on the bench page.
- `browser-core`: same trace as `asil` with another LED.
- `browser-page`: LED selector in the browser. This capability comes from `p14-browser-page`, which is archived first.

## Impact

- Go: `internal/plant` (loading only), `internal/cli`, `internal/lifecycle`, `internal/scenario`, `internal/control`,
  `internal/supervisor`, `internal/apperr`, `cmd/browserdata`; a small new command that computes LED tables.
- Data: new keys in `plant/leds/*.toml` and `plant/lights/*.toml`, seven new LED files.
- Pages: `ui/web`, `browser/`. Docs: `plant/README.md`, `docs/web-api.md`, `README.md`.
- Not touched: the C++ physics, the firmware, the bus, the curves of the measured lights.

## Left out

- NTG35: no datasheet, no electrical test, maker unknown (design, D7). Left out for now, to be researched later; the docs say so. Deep red and UV: lumens say little there.
- Different LEDs per channel, and boost drivers with more than one channel: format designed (D6), built with the first
  light that needs them.
- More lights and their tiers, and the Emisar DA1K as test of an unmeasured model: the format leaves room (D8, D9).
