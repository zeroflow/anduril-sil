# Design

## Context

See proposal.md for the reason. Two recordings of 2026-12-26 have the light
every 0.5 s and the head surface every second, for 322 and 290 s of turbo. In
run 1 a white door moved during the first 5 s; run 2 is undisturbed. The old
model has a head and a driver node in series; the driver node holds the MCU's
sensor and loses heat to the air.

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
matter. It gives the current at every step, and with it the flux curve. Run 2
adds turbo itself (code 255), so the curve is measured from 0.8 to 2.75 A per
LED; both runs give the same ratios within 0.4 %.

### D2: Flux drop from the drift within steps

Within a step the current is constant, so the light changes only with the
temperature. Pooled over both runs, 0.28 % per kelvin of the head fits best.
The first 12 s of turbo, where the head warms by 7 C at full current, give
0.31 with the measured head and 0.34 with the bench's, which leads it slightly;
the later steps give 0.20 to 0.26. The model takes 0.30, range 0.25 to 0.34.
One parameter over the head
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

### D4: Heat values from run 1, run 2 as the check

The real host firmware ran against the plant for every trial. Residuals in run
1: head from 4 s on (0.7 C), light from 26 s on with a free scale (1.5 %). Run
2, with the values unchanged, is a blind prediction: light 2.6 % of the start
level rms and at most 7.2 %, head on average 1.6 C too warm.

A joint fit of both runs was tried and not taken. It lowers the light error of
run 2 to 2.0 %, but takes the first step-down 4 s too early (8 s, measured
12.5 s; 10 s with the values of run 1), and which points it hits depends on the values to a few
percent. A start temperature of the body per run improves the fit little and
comes out at -0.7 and +0.5 C, both within 1.6 sigma of zero and with the
opposite sign to what the runs' history suggests, so the values are shared and
both runs start with the body at the head's temperature.

### D5: Check and tolerances

`TestX4TurboMeasured` runs both scenarios, 15 times each from 5 or 7 s on, and
the head at 17 s too.

- Light 7 %. The sensor's resolution is below 0.2 %. The room and the start
  temperature are known to about 1 C and 0.5 C; in the model they move single
  points by 4.3 and 4.7 %, together 6.4 %, because a step-down comes earlier or
  later. The rest is reserve for one more or less step (3.5 %).
- Run 1 has a free scale, run 2 is tied to its start level.
- Run 2 misses the limit at 75, 180, 210 and 240 s, by up to 13 %. The runs
  themselves differ by 10 % at 180 s, so the limit is narrower than the light
  repeats. It stays, and the misses are listed; one that disappears fails the
  test.
- Head 1.5 C: sensor 0.5 C, emissivity of the tape 0.5 C, start conditions
  0.4 C, 1 s between readings at up to 0.7 C/s. Together 1.0 C, plus reserve.
- The head of run 2 has a free factor on its rise above the room (1.06), since
  its difference to run 1 is one of the reading: absolute it would be up to
  2.6 C off.

## Risks / Trade-offs

- [Sensor error and conductance to the head compensate] → the model assumes an
  exact sensor. A one-point check at rest suggests that it reads 0 to 2 C high;
  `x4-stellar.toml` and `x4-stellar.md` give the range.
- [All heat values rest on the estimated LED power] → stated in the model file.
- [`asil compare` on `plant-thermal`] → the first step-down now comes 7 s after
  turbo. The firmware checks the temperature once per second; the AVR image acts
  one check earlier (1.0 s) at the same temperature, later up to 3.6 s apart.
  The limit is 0.36 s there. Same levels, same order. The limits are the
  maintainer's decision, so the comparison stays red until then.

## Open Questions

Proposed rule for `asil compare`, not implemented: a manifest entry names a
plant scenario whose level the temperature regulation sets. In it, from the
first step-down after turbo to the next button change, `dbg.level` keeps "same
values in the same order", but instead of the time limit per change

- the first step-down may lie one temperature check (1 s) further apart than
  the normal tolerance, and
- the two levels may never be more than 3 apart.

Everything before and after, `dbg.state`, and all other scenarios keep today's
limits. On `plant-thermal` it gives 1.01 s (1.36 s allowed) and 3 levels. The
int16 canary is found in `ramp-stepped` and the missing interrupt time in
`battcheck-3c`; both have no plant, so the rule cannot reach them. It is not
blind in its own window either: a sensor error of 0.25 C on one side already
changes the lowest level and fails.
