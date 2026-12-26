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

## Brightness and turbo in one recording

A phone's light sensor records the ramp steps and the turbo curve;
`bin/luxlog.py` compares them with the bench. All values are percent of
the start of turbo, so the lux reading needs no calibration. They rest on
**estimated** plant data (LED curve, thermal values, sense resistors): a
difference points at `plant/lights/x4-stellar.toml` and the LED model first,
not at the firmware.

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
   has levelled out: on the bench 6 to 7 minutes after 2C. Switch the light
   off earlier when it gets too hot.

A miscounted step does no harm: the script groups equal brightnesses. The
darkest one or two steps usually disappear in the sensor's noise. If turbo
and step 7 read the same, the sensor is saturated: more distance.

| Step, from the top | 7 | 6 | 5 | 4 | 3 | 2 |
|---|---|---|---|---|---|---|
| Bench | 56 % | 30 % | 14 % | 5 % | 1.4 % | 0.26 % |
| Real light | 57-62 % | 32-35 % | 15-17 % | 5-6 % | 1.2-1.3 % | 0.26-0.32 % |

| Turbo after | 30 s | 60 s | 90 s | 2 min | 3 min | 5 min | 6 min |
|---|---|---|---|---|---|---|---|
| Bench | 100 % | 91 % | 42 % | 28 % | 22 % | 18 % | 17 % |
| Real light | 91 % | 77 % | 65 % | 59 % | light off at 174 s (about 45 %) | | |

Real light: one run on 2026-12-24 with a full `samsung-50s`, data in
[`data/x4-2026-12-24.csv`](data/x4-2026-12-24.csv); about 22 to 23 C,
thermal limit at its default, light free-standing, switched off by hand. The ranges come from two turbo
starts (276 and 253 lx); the phone's sensor resolves about 8 %. The ramp
matches. Turbo does not: the real light fades from about 17 s on and has no
steep drop. In a trial with 36 variants of the thermal values none reproduced
this, so the model seems to lack an effect, for example the LEDs giving less
light when hot. The turbo did not level out in this run.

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

Optional, with a clamp meter at the tail: battery current 1 s into turbo,
bench 10.3 A, review 11.8 A.

## Result

- 2026-12-24, `samsung-50s`. Firmware: the newest 0461 build by the
  maintainer's word, readout not noted.
- Battery check (3C): 4.08 V, no multimeter at hand. An earlier comparison
  with a multimeter agreed within 0.05 V.
- Open: aux colours, a turbo run until the brightness levels out.
- Differences and what they point at:
