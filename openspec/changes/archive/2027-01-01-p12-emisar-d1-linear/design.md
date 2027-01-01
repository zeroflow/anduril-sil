# Design

## Context

See proposal.md for the reason. Templates are the D4v2 (same chip, PWM with a changing period, body
node), the D4K (same battery divider and aux wiring) and the 0273 (last light added). The page for the
real light is `docs/hardware-checks/d1v2.md`.

Marks: **sourced** (a named source says it), **measured** (in the bench or on hardware), **estimate**.

"This light" means the target 0125 with one SFT-40 6500 K.

## What the firmware uses

| Part | This light | Status |
|---|---|---|
| Level | OCR1A (PB3) with the period in ICR1: 16383 at the lowest levels, 255 from level 80 up | as the D4v2; the plant key `top_ch` covers it |
| Op-amp enable | PB0 | plain output |
| Battery | ADC6 with divider 4.3, slope 1046 | as the D4K |
| Switch | PB2 | only the board line differs |
| Aux, button LED | PA5, PA4, PA3; PA2 | as the D4K |
| Ramp | 150 levels; ceiling 130, floor 11; steps 11, 30, 50, 70, 90, 110, 130; turbo 150 | the KR4 configuration without a FET |
| Heat | limit 45 °C, faster step-down above level 140, no step-down below level 80, no default calibration | as below |

**No emulator change.** Both emulators boot and run the unmodified image; the comparison lists no
difference (largest 0.2 ms, median at most 1 us).

**Sensor calibration.** The firmware's calibration value is 0 until a factory reset sets it, and
flashing over the ISP erases the EEPROM with the fuses the Anduril repo sets. Without a reset
afterwards the light regulates to 45 °C on an uncalibrated sensor. How far that sensor is off is a
property of the chip: `sensor_offset` in the scenarios, and only the light's own readout tells it.

## Decisions

### D1: The existing driver type `linear-pwm`

One channel, `duty_ch` OCR1A over `top_ch` ICR1, one LED, `enable` PB0. The cell carries the LED
current, and what the LED leaves of the cell's voltage is heat in the driver, next to the sensor.
That covered everything the start model needed, without plant code.

Not modelled: the op-amp's offset. Level 1 has PWM 0 in the ramp table, so the model gives no light
there. The lowest level the page measures is 11.

### D2: Start values

| Value | Start value | Status |
|---|---|---|
| LED current at level 150 | 7.5 A, plausible 5 to 9 | **estimate** from three statements about related lights: 9 A for the SFT-40 in the KR1 (budgetlightforum.com/t/57210), 7.5 A in the DM11 with this LED (t/69864), 5 A in a D1 with another LED (tgreviews.com, 2022-08-13) |
| LED curve to 9 A | one test of an SFT-40 (budgetlightforum.com/t/67043), scaled to flux in the light | **sourced** for the shape, **estimate** for lumens |
| Loss with temperature | 0.19 % per C (Luminus PDS-003134) | **sourced** |
| Heat values | the 0273's fit, head and body times 95/75 for the weight | **estimate** |
| Cell | `sony-vtc6` | the cell of the measured light |

### D3: Prediction before the measurement

Steps, turbo and ceiling, each with a range from changing one estimate at a time, committed before any
recording was opened (`4a5ac09`). The steps recording fell inside all ranges.

### D4: From the first miss to the fit

The sections are in the order in which things were learned; the last one holds.

Turbo run 1 missed the start model by 18 points and 3.5 C rms. The real light keeps full level for
55 s, then falls within 45 s to a fifth, below the value it settles at.

**Run 1 started after cooling with water**, so the inside was colder than the head by an unknown amount.
That competes with every explanation below. It was not known when this table was made; the tests with it, and what
each explanation predicts for the next runs, are in `docs/hardware-checks/d1v2.md`. In short: a
cold start alone fits no better (2.9 to 4.2 points), a resistance fits better with or without it, and
run 1 alone cannot decide.

**A worn cell acts like the resistance.** The cells were of different age, so what fits run 1 as a resistance may be
that run's cell. The page has the study of the start conditions.

The first tests used a fast copy of plant and regulation (not committed). Each was fitted to
turbo run 1 together with the steps, with all heat values and the sensor error free:

| Cause | Light, points rms | Head, C rms | Result |
|---|---|---|---|
| Start model, nothing changed | 16 | 3.4 | |
| Heat values and sensor error alone | 3.2 to 3.5 | 0.9 | explains most of the miss, not the shape: the light starts to fall too early and then too slowly |
| Resistance, heat in the tube | 1.4 to 2.2 | 0.6 to 0.9 | best fit, a hint |
| Resistance, heat on the driver board | 3.3 to 3.4 | 0.85 | no better than none |
| LED current 9 A, no resistance | 1.5 | 0.8 | ruled out by the steps: level 130 to turbo and the others miss by five times their error |
| Part of the regulator's heat goes straight to head or body | 3.3 to 3.7 | 0.8 | no gain; tested without the steps |
| Sensor follows the board with a delay | 3.0 | 0.9 | little gain; tested without the steps |
| Board coupled to the body too | 4.9 | 2.0 | worse; tested without the steps |
| Driver board up to 4 C colder than the head at the start, tube not | 3.3 | 1.0 | too narrow a test, see above |

**What a resistance would do.** In turbo it takes most of the voltage that the LED leaves, so the regulator
would be almost fully open and hardly heat the board: the sensor would lag behind the head. When the firmware
steps down, the regulator has to take more voltage at a still large current. The board gets more heat
although the light gets less, and the firmware overshoots.

**Checked with the real firmware** in the bench: two fits with the resistance miss by 1.4 and 2.0 points
and 1.2 and 0.6 C, the one without it by 3.4 points and 0.9 C.

**Not proven.** The fits agree on a resistance, not on its size (0.07 to 0.14 ohm), nor on the
current (5.9 to 6.9 A) and the sensor error (-1 to -6 C): these replace each other. The light also fades
faster at a constant level than the LED's 0.19 % per C explains; the LED being warmer than the head by
some degrees would do it. A turbo start from a cell at 3.75 V would test the resistance directly: with
it the light starts at about 75 to 90 % of that with a full cell, without it at about 100 %.

**The plant key:** `r_tube_ohm` for a regulated channel. `r_ohm` could not be used: it needs `switched`,
which means a FET without a regulator. A channel without the key computes exactly as before.

**Alternative:** the resistance in the cell's own `ri_ohm`. Rejected: the bench does not model the
cell's own heat, so the heat would vanish, and the cell file is shared with other lights.

**After the ceiling run (2026-12-31).** Two candidates fit steps, ceiling and run 1: A, no resistance and a worn cell in run 1; B,
60 to 85 mOhm in the light and a cold start of run 1. Both have a light driver board, hardly connected to the
head, and a sensor that reads 8 to 10 C low in the bench's terms. A rested turbo run separates them (below 90 % after about
10 s or after about 55 s). Both miss the shape of the ceiling run, which needs a delay of 5 to 8 s between the regulator's
heat and the sensor. The plant has none.

Options for the owner at that time:

1. **A delay of the sensor** as an optional key of the light model, one time constant. Smallest change, and the
   only one tried that helps. Other lights do not use it.
2. **A second node on the driver board** (regulator and controller). Nearer to the real thing, but two more
   values that the recordings cannot tell apart.
3. **No new part:** accept about 4 to 5 points rms at the ceiling and list the misses.

Recommended: 1. **The owner approved it on 2026-12-31.**

**After turbo runs 2 and 3 (2026-12-31), the result.** Neither candidate met its frozen criteria: B missed three of four, A
the light at 30 s by 20 points. With the real firmware the delay alone stays at 4.0 to 5.0 points, the resistance alone at 3.3 to 4.7, both
together at 1.8 (ceiling), 3.2 (run 3) and 2.7 (run 2). So the D1 uses both keys: `r_tube_ohm` 0.042 and `sensor_delay_s` 8. Run 1 follows
with a cell 10 mOhm worse and without a cold inside. What stays open (resistance of light or cell, size of the delay, sensor error, a first drop
that comes 6 s late) is on the page.

The delay is a first-order lag of what the firmware reads, not a third heat store on the board: it takes no heat, so it cannot change the plant's
energy balance, and lights without the key do not even compute it.

**Turbo run 4, the held-out check (2027-01-01).** All criteria hold but one: 48.0 % of light at 1 min, allowed are at most 47 %. Against the recording the bench is at 3.6 points and
1.9 C rms, limits 4.5 and 2.5. **The owner accepted the model with this miss;** no value, limit or prediction was changed. The test lists it.

### D5: Suite

- Scenarios and tolerances of the 0273. `aux_chatter` is a known issue, as on the other lights
  with this firmware part. Replays: `d1v2-aux-chatter-canary`, `d1v2-therm-stepdown-floor`.
- `plant-thermal` needs at least 1 °C between its limit and both the peak and the values from 480 s on. The limit is 48 °C, as on
  the D4K, the D4S and the 0273; the ambient temperature follows from the fit. At 34 °C the sensor peaks at 49.8 °C and is at most 46.1 °C from
  480 s on. At 32 °C the peak is 47.7 °C and the check could not decide; at 35 °C only 1.0 °C is left at the end.
- Eight goldens, recorded after the owner had seen them (approved 2027-01-01).

### D6: Stop and ask

- Before goldens are recorded, before push and PR, before merge.
- A trace or golden of another light changes.
- The cause of a deviation is unknown. No value is added to the model only because it fits.
- The frozen prediction for the held-out run fails. *It did, in one criterion; the owner accepted it.*

## Risks / Trade-offs

- [Fit to one light and one cell] → a second turbo recording that was not used checks it.
- [LED current, resistance, sensor error and heat values replace each other in part] → the ceiling
  recording and the light's own temperature readout come before the final fit.
- [Lights of this name exist with other drivers and LEDs] → the light model says which one it is for.
