# Design

## Context

See proposal.md for the reason. The recording of 2026-12-26 has the light every
0.5 s and the head surface every second, for 322 s of turbo. The light before
about 25 s is disturbed: the maintainer left the room and closed a white door,
and the room reflects differently afterwards. The old model has a head and a
driver node in series; the driver node holds the MCU's sensor and loses heat
to the air.

## Goals / Non-Goals

**Goals:** a model with few parameters that explains light and head temperature
through the real firmware's regulation; an honest record of what the data
cannot tell apart.

**Non-Goals:** absolute lumens, forward voltage, other lights, an error of the
MCU's sensor as a parameter, changes of `asil compare` or the invariants.

## Decisions

### D1: The light curve gives the DAC code

The light is constant for up to 50 s and changes in short falls between these
steps. The ratios between the last ten steps match the ratios between ten
neighbouring codes of the firmware's ramp table (74 to 102) with one common
exponent (0.86 to 0.93 between neighbours), and the steps before continue it up
to code 219 at 25 to 34 s. This uses only ratios, so an unknown scale does not
matter. It gives the current at every step, and with it the flux curve from 0.8
to 2.4 A per LED. Turbo itself (code 255) is extrapolated with the slope at the
top, exponent 0.76.

### D2: Flux drop from the drift within steps

Within a step the current is constant, so the light changes only with the
temperature. Pooled over all steps from 25 s on, 0.26 % per kelvin of the head
fits best, 0.16 to 0.36 % about equally well. One parameter over the head
temperature; the extra heating of the LED above the head depends on the current
and is in the flux curve. A thermal resistance per LED was left out: this data
cannot separate it from the curve.

### D3: Body as a third node, optional

Two nodes cannot follow the head and the step-downs together (sum of squares
2730 against 160 for 153 values). The head behaves like 43 J/K with a second
store of 40 J/K behind it. The store hangs on the head only and loses no heat
itself; a loss from the body fits the head temperature as well (0.2 C rms), so
the simpler form was taken.

Alternative: move the MCU's node to the second store. It would be 12 to 19 C
colder than the head, and the firmware would not step down.

### D4: Fit with the firmware in the loop

The real host firmware ran against the plant for every trial. Residuals: head
from 4 s on (0.7 C), light from 26 s on with a free scale (1.5 %). Room 24.5 C
and head 26.5 C at the start are measured.

### D5: Check and tolerances

`TestX4TurboMeasured` runs `docs/hardware-checks/x4-turbo.json` and compares 13
times from 30 to 300 s, and the head at 5, 10 and 17 s too.

- Light 7 %. The sensor's resolution is below 0.2 %. The room and the start
  temperature are known to about 1 C and 0.5 C; in the model they move single
  points by 4.3 and 4.7 %, together 6.4 %, because a step-down comes earlier or
  later. The rest is reserve for one more or less step (3.5 %).
- Head 1.5 C: sensor 0.5 C, emissivity of the tape 0.5 C, start conditions
  0.4 C, 1 s between readings at up to 0.7 C/s. Together 1.0 C, plus reserve.

## Risks / Trade-offs

- [Sensor error and conductance to the head compensate] → the model assumes an
  exact sensor; `x4-stellar.toml` and `x4-stellar.md` give the range.
- [All heat values rest on the estimated LED power] → stated in the model file.
- [`asil compare` on `plant-thermal`] → the first step-down now comes 7 s after
  turbo. The firmware checks the temperature once per second; the AVR image acts
  one check earlier (1.0 s) at the same temperature, later up to 3.6 s apart.
  The limit is 0.36 s there. Same levels, same order. The limits are the
  maintainer's decision, so the comparison stays red until then.
