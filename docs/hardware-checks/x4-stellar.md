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
| Ramp steps, Simple UI | off, hold until the top | 5 distinct brightnesses, then it stays at the top | |
| Ramp steps, after 10H | off, hold until the top | 7 distinct brightnesses, then it stays at the top | |
| Turbo | after 10H: 1C, then 2C while on | visibly brighter than the top step | |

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

## Brightness

Needs a lux meter or a phone lux app. Fix the light and the sensor (1 m, or
bounced off a white ceiling), keep both in place and use a dark room. Only
ratios count, so the absolute reading does not matter. The bench ratios rest
on the estimated LED curve; expect a rough match, not an exact one.

Hold from off, count the steps, and let go at the wanted one: the light stays
there. Read the lux value within a few seconds.

| Compare (after 10H) | Bench | Lux A | Lux B | Real ratio |
|---|---|---|---|---|
| A = turbo, B = top step (7) | 1.8 | | | |
| A = step 7, B = step 6 | 1.9 | | | |
| A = step 6, B = step 5 | 2.2 | | | |
| A = step 5, B = step 4 | 2.7 | | | |

## Turbo over time

Full `samsung-50s` cell, 25 C ambient, no airflow, light standing free. The
times and values below rest on **estimated** plant data (thermal values,
LED forward voltage, sense resistors); a difference here points at the model
in `plant/lights/x4-stellar.toml` first, not at the firmware.

| Check | Bench | Real light |
|---|---|---|
| Lux after 1 min, relative to the start | 95 % | |
| Lux after 2 min | 29 % | |
| Lux after 5 min | 18 % | |
| Time until half the starting lux | 94 s | |
| Battery current 1 s into turbo (optional, needs a clamp meter at the tail) | 10.3 A (review: 11.8 A) | |

Stop the turbo check when the light gets too hot to hold.

### Logging with a phone

[phyphox](https://phyphox.org) (Android; iPhones give apps no lux values)
serves its sensor data over the local network. `bin/luxlog.py` starts the
measurement, saves the values while it runs and compares them with the bench:

```sh
bin/luxlog.py log http://PHONE:8080 out/turbo.csv --seconds 330
build/asil run docs/hardware-checks/x4-turbo.json --target fireflies/lume-x1/attiny1616 --trace build/x4-turbo.ndjson
bin/luxlog.py compare out/turbo.csv build/x4-turbo.ndjson
```

1. Phone and computer in the same network. In phyphox open "Light", then
   "Allow remote access" in the menu; it shows the address. Anyone in the
   network can read and control the experiment until you turn it off.
2. Keep the screen on and the light off the sensor's direct axis. The lux
   value must still rise in turbo; if it does not, the sensor is saturated.
3. Start `log` (it clears the open phyphox measurement), then 1C, then 2C.

## Result

- Date, firmware readout, cell:
- Differences and what they point at:
