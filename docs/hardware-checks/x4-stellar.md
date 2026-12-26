# Hardware check: FireflyLite X4 Stellar (0461)

Bench predictions for `fireflies/lume-x1/attiny1616`, with a column for the
real light. The predictions come from `asil run` traces on the commit in
`anduril.lock` (turbo curve and blink times: change `p6-yasimavr-attiny1616`,
the rest `p4-attiny1616-lume-x1`).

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
| Battery check speed | 3C, one digit of several blinks | blinks 413 ms apart, 423 ms on the AVR image (`--backend avr`) | |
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

## Brightness and turbo in one recording

A phone's light sensor records the ramp steps and the turbo curve;
`bin/luxlog.py` compares them with the bench. All values are percent of
the start of turbo, so the lux reading needs no calibration. What the values
rest on: "Measured and estimated" below.

It needs [phyphox](https://phyphox.org) on Android (iPhones give apps no lux
values), with the phone reachable from the computer. Open "Light", then allow
remote access in the menu; phyphox shows the address. Anyone in the network
can control the experiment until you turn that off.

```sh
bin/luxlog.py log http://PHONE:8080 out/x4.csv
build/asil run docs/hardware-checks/x4-check.json --target fireflies/lume-x1/attiny1616 --trace build/x4-check.ndjson
bin/luxlog.py compare out/x4.csv build/x4-check.ndjson
```

Before: full `samsung-50s` cell, about 25 C, no airflow, dark room. Fix the
light and the phone, screen on, the beam not straight at the sensor. If the
Simple UI is active, 10H once; then the light off.

1. Start `log` with the light off (it clears the open phyphox measurement)
   and wait 5 s.
2. Up, one step at a time: hold for about half a second, let go, wait 3 to
   4 s. Seven steps, the first from off.
3. Down the same way with click, then hold (2H). Six steps.
4. Up and down once more.
5. 2C for turbo, then touch nothing. `log` ends by itself when the brightness
   has levelled out: on the bench 5 to 6 minutes after 2C. Switch the light
   off earlier when it gets too hot.

A miscounted step does no harm: the script groups equal brightnesses. The
darkest one or two steps usually disappear in the sensor's noise. If turbo
and step 7 read the same, the sensor is saturated: more distance.

| Step, from the top | 7 | 6 | 5 | 4 | 3 | 2 |
|---|---|---|---|---|---|---|
| Bench | 61 % | 32 % | 15 % | 5.5 % | 1.5 % | 0.28 % |
| Real light | 57-62 % | 32-35 % | 15-17 % | 5-6 % | 1.2-1.3 % | 0.26-0.32 % |

| Turbo after | 30 s | 60 s | 90 s | 2 min | 3 min | 4 min | 5 min | 6 min |
|---|---|---|---|---|---|---|---|---|
| Bench, 25 C, after the ramp | 89 % | 70 % | 59 % | 49 % | 40 % | 34 % | 34 % | 32 % |
| Bench, 22.5 C, after the ramp | 95 % | 73 % | 63 % | 55 % | | | | |
| Phone, 2026-12-24 | 91 % | 77 % | 65 % | 59 % | light off at 174 s (about 45 %) | | | |

Phone: one run with a full `samsung-50s`, data in
[`data/x4-2026-12-24.csv`](data/x4-2026-12-24.csv); about 22 to 23 C,
thermal limit at its default, light free-standing, switched off by hand. The ranges come from two turbo
starts (276 and 253 lx); the phone's sensor resolves about 8 %. This run was not
used for the fit below: at 22.5 C the bench is within 4 points of it, also in
the ramp.

## Turbo with light and head temperature, 2026-12-26

Data: [`data/x4-2026-12-26.csv`](data/x4-2026-12-26.csv). Ceiling bounce in a
dark room, TSL2561 every 0.5 s, MLX90614 from about 1 cm on black tape on the
finned head (it read 60.4 C at 60 C). `ambient_c` is the MLX90614's own
temperature; the room had 24.5 C. Tail stand, still air, `samsung-50s`, 3C 4.17 V
before and 4.07 V after, thermal limit not changed. Turbo starts at
t = 40.8 s, dark is 0.49 lx.

**The light of the first 25 s of turbo is disturbed.** The maintainer left the
room after 2C and closed a white door; the exact time is not known. The light
is at 88 % of its peak for 4 s and at the peak from 5 s on. The room reflects
differently before and after, so neither value can be tied to the later light,
and the light at the start of turbo is not measured. Only the light from 25 s on
is used, with a free scale. The head temperature is valid throughout.

Bench: [`x4-turbo.json`](x4-turbo.json), 100 % is the light at 30 s.

| Turbo after | 17 s | 30 s | 60 s | 90 s | 2 min | 3 min | 4 min | 5 min |
|---|---|---|---|---|---|---|---|---|
| Light, measured | disturbed | 100 % | 85 % | 70 % | 60 % | 47 % | 41 % | 39 % |
| Light, bench | | 100 % | 82 % | 68 % | 60 % | 46 % | 40 % | 38 % |
| Head, measured | 37.5 C | 43.0 C | 51.7 C | 54.8 C | 56.8 C | 57.0 C | 56.5 C | 56.0 C |
| Head, bench | 37.3 C | 43.3 C | 51.4 C | 54.7 C | 56.1 C | 56.2 C | 55.9 C | 55.5 C |
| MCU, bench | 36.6 C | 42.3 C | 49.9 C | 52.9 C | 54.2 C | 54.1 C | 53.8 C | 53.5 C |

`TestX4TurboMeasured` (`make e2e`) repeats this comparison, within 7 % for the
light and 1.5 C for the head. By hand (the recording has a marker row, which
needs the `bin/luxlog.py` of branch `claude/feature-luxmeter-s3`):

```sh
build/asil run docs/hardware-checks/x4-turbo.json --target fireflies/lume-x1/attiny1616 --trace build/x4-turbo.ndjson
bin/luxlog.py compare docs/hardware-checks/data/x4-2026-12-26.csv build/x4-turbo.ndjson
```

### What it shows

- **Most of the loss is the firmware's.** The light falls in steps that match
  single levels of the ramp table, 145 at 30 s down to 113 at 5 min. On the
  bench, 5 min into turbo, the lower current leaves 36 % of the light and the
  heat takes 8 % of that. The heat's share is 5 to 11 % over the range of the
  flux drop below.
- **Battery sag plays no part.** The bench reaches the commanded current
  throughout; the measured light is constant within each step.
- **Why the head settles at 56 to 57 C with a limit of 50 C.** The firmware's
  zero is 1.85 C off (it counts 275 K as 0 C) and it reacts only from 2 C above
  the limit, so it lets the MCU reach 53.9 C. The other 2 to 3 C lie between
  MCU and surface.
- **Cannot be told apart:** those 2 to 3 C as a real difference, an error of the
  MCU's sensor (typically +-3 C by the datasheet), and an error of the surface
  reading. The bench assumes an exact sensor. Sensor errors from -2 to +4 C fit
  as well, each with another conductance between MCU and head.

### Measured and estimated

| Value | Bench | Status |
|---|---|---|
| Shape of the flux curve, 0.8 to 2.4 A per LED | `ffl351a.toml` | measured (relative) |
| Flux at turbo relative to that | exponent 0.76 | extrapolated |
| Flux below 0.8 A | old curve, scaled | estimate; the phone's ramp steps agree |
| Flux loss with temperature | 0.26 % per kelvin of the head | fitted, 0.16 to 0.36 % |
| Head, heat capacity | 43 J/K | fitted, +-5 |
| Tube and cell, heat capacity | 40 J/K, 0.5 W/K to the head | fitted, 30 to 60 J/K |
| Heat to the air | 0.264 W/K | fitted, +-0.03, still air in tail stand |
| MCU to head | 3.3 W/K | not separable from the sensor's error, 1.1 to 5.3 |
| Lumens, forward voltage, efficiency | | estimate; the fitted heat values scale with them |

### Next measurement

The same turbo run with the door closed from the start and nobody moving gives
the light at the start of turbo. It checks the extrapolated flux at turbo and
the total loss. It narrows the flux drop but does not settle it: the current
stays constant for only about 13 s.

A run from cold at a step that the firmware does not reduce settles the flux
drop: step 6 for 11 minutes. The bench loses 6 % there while the head warms by
23 C; 4 to 8 % over the range above.

For the sensor's error, read the light's own temperature (the temperature check
next to the battery check) with the whole light at room temperature. An exact
sensor shows about 2 C less than the room.

### Better sensor: OPT101 on an ESP32

[`luxmeter.yaml`](luxmeter.yaml) is an ESPHome light meter: OPT101 on an
ADS1115, and two DS18B20 for the light's head and the room. The wiring is in
the file. `log` takes its address in place of the phone's:

```sh
bin/luxlog.py log http://LUXMETER out/x4-turbo.csv
```

- The output is a voltage, linear in the light. Choose the distance so that
  turbo starts at 1.5 to 1.8 V; it saturates at about 2.0 V.
- The sensor also sees infrared: dark room, no sun, no incandescent lamps.
- Press the head probe onto bare metal near the LEDs, with some thermal paste,
  and tape it down. Keep the room probe away from the light.
- For the turbo curve alone, start with the light off for 5 s, then 1C, 2C.

The model's head temperature is the LED side, the probe sits outside, so the
probe should read lower and later.

Optional, with a clamp meter at the tail: battery current 1 s into turbo,
bench 10.3 A, review 11.8 A.

## Result

- 2026-12-24, `samsung-50s`. Firmware: the newest 0461 build by the
  maintainer's word, readout not noted.
- Battery check (3C): 4.08 V, no multimeter at hand. An earlier comparison
  with a multimeter agreed within 0.05 V.
- 2026-12-26: turbo until the light levelled out, with head temperature; the
  bench's thermal values and LED are fitted to it (above).
- Open: aux colours, the light at the start of turbo.
- Differences and what they point at:
