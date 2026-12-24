# Hardware check: FireflyLite X4 Stellar (0461)

Bench predictions for `fireflies/lume-x1/attiny1616`, with a column for the
real light. The predictions come from `asil run` traces on the commit in
`anduril.lock` (change `p4-attiny1616-lume-x1`).

Before you start:

- Enter the version check first: it says whether the light runs the firmware
  that the bench models. The release `r2026-12-11` has the same 0461 sources
  as the lock's upstream base.
- The predictions assume factory settings. Note any changed setting (ramp,
  aux, 2C style, thermal limit) instead of resetting the light, or compare
  only the rows it does not touch.
- "10H" is 9 clicks and a hold: it leaves the Simple UI, which is active
  after a factory reset.

## Firmware behaviour

These rows do not depend on estimated values.

| Check | How | Bench | Real light |
|---|---|---|---|
| Model number | off, 15 clicks | blinks 0-4-6-1 (0 is a very short blink), then a short buzz | |
| Build date | same readout, after the buzz | not modelled (the bench build carries a placeholder date); release: 2026-12-11 | |
| Ramp steps, Simple UI | off, hold until the top | 5 steps: levels 10, 35, 60, 85, 110 | |
| Ramp steps, after 10H | off, hold until the top | 7 steps: levels 10, 30, 50, 70, 90, 110, 130 | |
| Turbo | after 10H: 1C, then 2C while on | level 150, visibly above the top step | |

## Voltage measurement

Measure the resting cell with a multimeter, then put it in and wait a few
seconds. The bench feeds an exact voltage; the real reading also contains the
part's reference tolerance and any drop between cell and MCU.

| Cell | Battery check (3C) on the bench | Lockout colour (4C) on the bench | Multimeter | Real 3C | Real colour |
|---|---|---|---|---|---|
| 3.40 V | 3.40 | yellow (red + green) | | | |
| 3.60 V | 3.59 | green | | | |
| 3.80 V | 3.79 | cyan (green + blue) | | | |
| 4.00 V | 4.00 | blue | | | |
| 4.15 V | 4.15 | purple (red + blue) | | | |

The bench switches between green and cyan between 3.685 and 3.690 V. Near
that voltage the colour can flicker (the known issue `aux_chatter`).

## Turbo

Full `samsung-50s` cell, 25 C ambient, no airflow, light standing free. The
times and values below rest on **estimated** plant data (thermal values,
LED forward voltage, sense resistors); a difference here points at the model
in `plant/lights/x4-stellar.toml` first, not at the firmware.

| Check | Bench | Real light |
|---|---|---|
| First step down after | 52 s | |
| Level after 60 s / 2 min / 5 min | 148 / 109 / 97 | |
| Light after 2 min relative to the start | 29 % | |
| Battery current 1 s into turbo | 10.3 A (review: 11.8 A) | |

Stop the turbo check when the light gets too hot to hold.

## Result

- Date, firmware readout, cell:
- Differences and what they point at:
