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

### D6: Run 3 as the check of the final model

Recorded after all values were final. The room was not noted; the bench uses
24.5 C as in the other runs. All checked points are inside D5's limits, with the
light tied to its start level and the head absolute. The light is 1.7 points of
the start level off (rms), the head 0.4 C. The head agrees with run 1, so the
head of run 2 is the outlier. From 13 to 23 s the light falls faster than the
bench in all runs, by up to 6 or 7 points; the check has no light point there.

### D7: Own limits for the thermal regulation in `asil compare`

With the fitted values the first step-down of `plant-thermal` comes 7 s after
turbo. The firmware checks the temperature once per second, and the AVR image
acts one check earlier (1.0 s) at the same temperature; later steps are up to
3.6 s apart. The values and their order are the same. The time limit (0.36 s) is
made for code that takes time, not for a loop through the temperature.

User decision (2026-12-26): a plant scenario can be named in the manifest. From
its first thermal step-down to the next button change, `dbg.level` keeps "same
values in the same order", the first step-down may be up to 2.5 s apart in
total (about two checks), and the levels may be at most 3 apart at any time.
Everything else keeps its limits. The proposal had one check beyond the usual
tolerance for the first step (1.36 s); the user chose the wider margin.

What still fails: the int16 canary in `ramp-stepped` and the missing interrupt
time in `battcheck-3c`, neither of which has a plant. What passes now: a small
temperature error on one side. Against the AVR image, errors of the host
build's sensor from +0.15 to +0.5 C pass, +0.75 C and more fail; on the other
side -0.05 C passes and -0.1 C and less fail. +0.05 and +0.1 C fail as well,
because one step more or less before the light goes off changes the order. In all
of these the first step-down is within 1.02 s, so the wider margin let none of
them through that 1.36 s would have stopped. It adds a regulation that starts
up to one more check early or late.

## Risks / Trade-offs

- [Sensor error and conductance to the head compensate] → the model assumes an
  exact sensor. A one-point check at rest suggests that it reads 0 to 2 C high;
  `x4-stellar.toml` and `x4-stellar.md` give the range.
- [All heat values rest on the estimated LED power] → stated in the model file.
