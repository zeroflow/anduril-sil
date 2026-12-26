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

Three runs: [`run 1`](data/x4-2026-12-26.csv),
[`run 2`](data/x4-2026-12-26-run2.csv) and
[`run 3`](data/x4-2026-12-26-run3.csv). Ceiling bounce in a dark room, TSL2561
every 0.5 s, MLX90614 from about 1 cm on black tape on the finned head (it read
60.4 C at 60 C). The tape does not lie fully flat in the valleys between the
fins. `ambient_c` is the MLX90614's own temperature. Tail stand, still air,
`samsung-50s`, thermal limit not changed.

| | Run 1 | Run 2 | Run 3 |
|---|---|---|---|
| Battery before | 4.17 V (3C) | 4.19 V | not noted |
| Turbo starts at | 40.8 s | 56.4 s | 59.845 s |
| Head at the start | 26.5 C | 27.2 C | 26.0 C |
| Room | 24.5 C | about 24.5 C | not noted, bench 24.5 C |
| Before the run | held in the hand | charged in front of a fan | at rest |
| Disturbance | light of the first 5 s | none | none |

In run 1 the maintainer left the room after 2C and closed a white door, so the
light at the start is not valid. From 5 to 12 s on it runs parallel to run 2
within 0.3 %.

The heat values are fitted to run 1 alone. The flux curve and the flux drop
come from runs 1 and 2. Run 3 was recorded after that, with the model unchanged.

Bench: `x4-turbo.json`, `x4-turbo-run2.json` and `x4-turbo-run3.json` in this
directory. 100 % is the light at the start of turbo (run 1: at 5.5 s).

| Turbo after | 10 s | 17 s | 30 s | 60 s | 90 s | 2 min | 3 min | 4 min | 4:45 |
|---|---|---|---|---|---|---|---|---|---|
| Light, run 1 | 99 % | 91 % | 86 % | 73 % | 60 % | 51 % | 40 % | 35 % | 33 % |
| Light, run 2 | 98 % | 91 % | 85 % | 71 % | 58 % | 50 % | 36 % | 34 % | 33 % |
| Light, run 3 | 98 % | 91 % | 87 % | 72 % | 59 % | 51 % | 40 % | 35 % | 33 % |
| Light, bench run 3 | 98 % | 95 % | 90 % | 72 % | 59 % | 52 % | 40 % | 35 % | 34 % |
| Head, run 1 | 32.8 C | 37.5 C | 43.0 C | 51.7 C | 54.8 C | 56.8 C | 57.0 C | 56.5 C | 56.1 C |
| Head, run 2 | 33.3 C | 37.4 C | 42.5 C | 49.9 C | 53.1 C | 54.8 C | 54.6 C | 53.7 C | 53.4 C |
| Head, run 3 | 32.6 C | 36.9 C | 42.9 C | 50.9 C | 54.8 C | 56.4 C | 56.4 C | 55.4 C | 54.7 C |
| Head, bench run 3 | 32.7 C | 36.8 C | 43.0 C | 51.5 C | 54.9 C | 56.1 C | 56.1 C | 55.7 C | 55.5 C |

Over run 3 from 2 s on, the bench is 1.7 points of the start level off in the
light (rms) and 0.4 C in the head. Its first step-down comes at 13.3 s, the
light's at about 12.5 s. The largest error is 6 points at 20 s: the light falls
faster from 13 to 23 s than the bench, in all three runs. The checked times
below leave that part out.

`TestX4TurboMeasured` (`make e2e`) repeats this comparison, within 7 % for the
light and 1.5 C for the head. In run 2 the light is beyond that at 75 s (7 %),
180 s (13 %), 210 s (11 %) and 240 s (8 %). The test lists these four as known
misses. The two runs differ by 10 % themselves at 180 s: which second a
step-down falls on depends on small differences. A joint fit did not cure it;
changing any of its values by 7 % moves the largest error between 6 and 14 %,
and its first step-down came 4 s too early.

Run 3 is within both limits everywhere, with the head compared absolutely.

By hand:

```sh
build/asil run docs/hardware-checks/x4-turbo-run2.json --target fireflies/lume-x1/attiny1616 --trace build/x4-turbo.ndjson
bin/luxlog.py compare docs/hardware-checks/data/x4-2026-12-26-run2.csv build/x4-turbo.ndjson
```

### What it shows

- **Most of the loss is the firmware's.** The light is constant for 12 s but
  for a slow fall of 2 %, then falls in steps that match single levels of the
  ramp table, down to level 113. On the bench, 5 min into turbo, the lower
  current leaves 36 % of the light and the heat takes about 9 % of that.
- **Battery sag plays no part.** The bench reaches the commanded current
  throughout; the measured light is constant within each step.
- **Why the head settles at 53 to 57 C with a limit of 50 C.** The firmware's
  zero is 1.85 C off (it counts 275 K as 0 C) and it reacts only from 2 C above
  the limit, so it lets the MCU reach 53.9 C. The rest lies between MCU and
  surface.
- **The lower head in run 2 is most likely the reading.** The difference grows
  from 0 at 17 s to 2.7 C at the end, while both runs settle at the same level,
  so the same heat leaves the same MCU temperature. A cooler tube at the start
  would show the opposite: on the bench, a tube 8 C cooler makes the head
  1.6 C cooler at 10 to 30 s and shifts it by less than 0.5 C after 90 s. Better cooling by
  moving air would end at a higher level. That leaves the MLX90614's aim or
  distance, or air that cools only the tape; the data does not tell these
  apart. Run 3 confirms it: its head agrees with run 1 and the bench again, so
  run 2 is the outlier, and the likely cause is the MLX90614's aim. The test
  compares the rise of run 2 with a free factor (1.06).
- **The MCU's sensor reads 0 to 2 C high.** Before run 2 the light's readout
  blinked 26 C with the head at 27.2 to 27.3 C. By the firmware's arithmetic
  26 stands for 27.85 to 28.85 C, so the sensor is 0.6 to 1.6 C high, if head
  and MCU had the same temperature and the calibration was never changed; with
  0.5 C for the MLX90614 it is 0.1 to 2.1 C. Charging warms the inside, which
  would make the true error smaller. This rules out the -2 and +4 C that the
  turbo curve alone allows. The bench still assumes an exact sensor.

### Measured and estimated

| Value | Bench | Status |
|---|---|---|
| Shape of the flux curve, 0.8 to 2.75 A per LED | `ffl351a.toml` | measured (relative), turbo included |
| Flux below 0.8 A | old curve, scaled | estimate; the phone's ramp steps agree |
| Flux loss with temperature | 0.30 % per kelvin of the head | fitted, 0.25 to 0.34 % |
| Head, heat capacity | 43 J/K | fitted, +-5 |
| Tube and cell, heat capacity | 40 J/K, 0.5 W/K to the head | fitted, 30 to 60 J/K |
| Heat to the air | 0.264 W/K | fitted, +-0.03, still air in tail stand |
| MCU to head | 3.3 W/K | with an exact sensor; about 1.8 with one that reads 2 C high |
| Lumens, forward voltage, efficiency | | estimate; the fitted heat values scale with them |

### Next measurement

A clamp meter at the tail, 1 s into turbo, helps most: all fitted heat values
rest on the estimated power of the LEDs. Bench 10.3 A, review 11.8 A.

A run from cold at a step that the firmware does not reduce checks the flux
drop at low current: step 6 for 11 minutes. The bench loses about 7 % there
while the head warms by 23 C; 6 to 8 % over the range above.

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

### Light and head temperature without contact: TSL2561 and MLX90614

[`luxmeter-s3.yaml`](luxmeter-s3.yaml) is an ESPHome logger on a Wemos LOLIN
S3 for a ceiling bounce measurement: the light shines at the ceiling, the
sensor lies next to it and also looks up. Only the relative curve counts.

| LOLIN S3 | TSL2561 | MLX90614 |
|---|---|---|
| 3V3 | VCC | VCC |
| GND | GND | GND |
| GPIO42 | SDA | SDA |
| GPIO41 | SCL | SCL |

The TSL2561's ADDR and INT stay open. Connect nothing to GPIO0: it carries the
on-board button. Point the MLX90614 from about 1 cm at matte black tape on the
light's head; from farther away it also sees what is beside the tape.

Setup, once:

1. Put `ap_password: "..."` (random, 8 characters or more) into a
   `secrets.yaml` next to the config, compile with ESPHome 2026.12.2 and flash
   the factory image at <https://web.esphome.io> (Chrome or Edge) over USB. If
   the board does not show up, hold button 0, press reset, let go. Press reset
   after flashing.
2. Enter the Wi-Fi in the same page. Without USB: join the access point
   `luxmeter-s3` with that password; its page asks for the Wi-Fi. It opens
   when no network is stored or the stored one is out of reach.
3. Unplug the board once: the MLX90614 uses the emissivity (0.95) only after
   its next power-up.

The LED is blue without Wi-Fi, green for 4 s once connected and red when a
sensor does not answer. During a measurement it stays dark, apart from a short
violet flash before the recording starts. After it: green for 4 s, or red.
A sensor connected later needs a reset.

```sh
bin/luxlog.py log http://luxmeter-s3.local out/x4-turbo.csv  # or its IP address
build/asil run docs/hardware-checks/x4-check.json --target fireflies/lume-x1/attiny1616 --trace build/x4-check.ndjson
bin/luxlog.py compare out/x4-turbo.csv build/x4-check.ndjson
```

1. Dark room, cell full, light off. Start `log`, wait for the first values and
   then 5 s more.
2. Light on, then turbo (1C, 2C), and touch nothing. `log` ends by itself when
   the brightness has levelled out, or with Ctrl-C.
3. The button on the board (GPIO0) sets a numbered marker, for example at a
   step. `log` shows it, the CSV keeps it with its time, and `compare` and
   `levels` list the markers with the light and head temperature at that
   moment. They do not affect the evaluation. No LED feedback while recording.

- A step of the sensor is about 0.4 lx: turbo should start at 100 lx or more.
  It saturates far above that, at 20000 lx or more. `log` says so then, and
  the light values are missing from the CSV.
- `log` turns the switch "Measurement" on and off. If it cannot end the
  measurement, the board does so after 25 minutes.
- The web page has no password: anyone in the network can read the values and
  use the switch. There is no update over the network, only over USB.

### Measuring tube: VEML7700

A closed tube with a VEML7700 (separate project `diy-integrating-sphere`)
reports lux instead of volts; `log` and `compare` tell the two apart. It is
not built yet. `log` warns above 1000 lx, where the sensor stops being linear.

```sh
bin/luxlog.py log http://luxmeter.local out/x4-runtime.csv --keep-going  # a whole cell, up to 6 h
bin/luxlog.py levels out/ramp.csv                      # the held levels
bin/luxlog.py levels out/ramp-1.csv out/ramp-2.csv     # same ramp, two apertures: is the sensor linear?
bin/luxlog.py levels out/repeat.csv --each             # spread when a light is put on again and again
```

With `--each`, take the light off between two readings: a change below 15 %
without a dark pause counts as the same level.

The model's head temperature is the LED side, the probe sits outside, so the
probe should read lower and later.

## Result

- 2026-12-24, `samsung-50s`. Firmware: the newest 0461 build by the
  maintainer's word, readout not noted.
- Battery check (3C): 4.08 V, no multimeter at hand. An earlier comparison
  with a multimeter agreed within 0.05 V.
- 2026-12-26: turbo until the light levelled out, three times, with head temperature;
  the bench's thermal values and LED are fitted to it (above).
- Open: aux colours.
- Differences and what they point at:
