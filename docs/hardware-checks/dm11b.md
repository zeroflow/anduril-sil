# Hardware check: boost driver 0273

For a real light that reports model 0273, with four LEDs. Nothing here flashes or resets
the light. Body, heat stores and load of the measured light are those of an Emisar D4v2, not of a
DM11, whatever the target is called; the bench shows it as "Emisar D4v2 (boost)". The start model rests on estimates; the model was then fitted to a real light (below).

"3C" is three clicks. "10H" is nine clicks and a hold. "Off" means the main light is off.

## Safety

- Turbo can burn skin and set things on fire at close range. Never look into the light,
  and never cover it.
- Tail stand on something that does not burn, still air. Stay next to it.
- **Stop (1C) at 70 °C on the head, or if turbo is still above 90 % of its start after
  2 minutes.** The bench falls below 90 % after 10 to 50 s, depending on the host.
- Stop also if the cell tube gets too hot to hold, or at any smell, flicker or noise. Then
  take the cell out.

## Needed

Setup as in `x4-stellar.md`: logger with light and head temperature, ceiling bounce, dark
room, black tape on the head. Do not move anything between or during recordings.
Full cell means at least 4.1 V at rest; note its type and age.

**1. Version, before anything else.** Off, **15C**. It blinks 0-2-7-3 (0 is a very short
blink), buzzes, then the date. Expected: 2026-12-11. Works in both UIs.

- Another model number: stop. This page does not fit.
- Date from 2025-07-07 to 2026-12-11: go on, no flashing. Another date: stop and ask.

**2. Settings, without changing them.**

| What | How | Meaning |
|---|---|---|
| UI | off, **3C**, and **2C** while it still blinks the voltage | temperature readout: Advanced UI. Nothing: Simple UI. In the Simple UI do not click 2C after the readout has ended: that turns on level 130 |
| Ramp style | off, hold until the top | visible steps, or smooth |
| Ceiling | then 1C (off), 2C from off | as bright as the top of the ramp: ceiling as expected |
| Thermal limit | cannot be read | note whether anybody ever changed it. Do not open the menu |

**3. Advanced UI, if step 2 says Simple UI:** off, **10H** once. This changes a setting;
**10C** from off puts it back at the end. Turbo does not exist in the Simple UI.

**4. Weight** with and without the cell. Are there domes on the LEDs?

**5. Voltage:** resting full cell with the multimeter, then **3C**. Note both.

**6. Temperature:** after at least an hour at rest: off, **3C**, then **2C** while it
blinks. Note the readout and the room temperature. 1C ends it.

**7. Steps**, one recording, full cell, light cold:

1. Off, **1C**. If the ramp is smooth: **3C** while on. Then 1C (off).
2. Start the recording. Hold from off until it lights: step 1. Wait 3 to 4 s.
3. Six times: hold about half a second until it changes once, release, wait 3 to 4 s.
4. Six times down: click, then hold about half a second (2H); wait 3 to 4 s.
5. **2C** while on: turbo. After 3 s 1C.
6. If you changed the ramp style: 1C, 3C, 1C puts it back.

**8. Ceiling**, light at room temperature, full cell: start the recording, then **2C from
off**. That is level 130, **not turbo**. 10 minutes, then 1C.

**9. Turbo run 1**, at room temperature after at least an hour, full cell. Start the
recording with the shortest interval, wait 10 s, then **1C, wait 2 s, 2C**. 10 minutes,
then 1C. Used for the fit.

**10. Turbo run 2**, the same again after full cooling and recharging. **Not used for the
fit**, only to check it. Hand it over separately.

A run does not count if the light was warm or the cell below 4.1 V at its start. If the
first 2C did not make it brighter than step 8, it was not turbo: see step 3.

## Optional

- Turbo from a cell at about 3.6 V: does the light start as bright as with a full cell?
  A boost driver should; this checks the input side.
- Low cell, about 3.0 V, level 1C only: does it light at all?
- Aux colour in lockout (4C, and 4C again) at a few cell voltages.
- Clamp meter in turbo. Only a rough check: a wire in place of the tailcap adds contacts.
  Nothing in the model depends on it.

## Prediction of the start model

Frozen before any recording was looked at. 25 °C, full cell, thermal limit 45 °C, Advanced UI,
a light of 75 g without the cell. Scenarios: `dm11b-steps.json`, `dm11b-ceiling.json`,
`dm11b-turbo.json`; all values with ranges: `data/dm11b-*-prediction.csv`. Light in percent
of the value 1 s after the level was reached. The ranges come from changing one estimate at a
time: current 1.8 to 2.2 A, efficiency 0.85 to 0.93, five heat values.

| Steps | 1 | 2 | 3 | 4 | 5 | 6 | 7 | turbo |
|---|---|---|---|---|---|---|---|---|
| Level | 10 | 30 | 50 | 70 | 90 | 110 | 130 | 150 |
| Light, % of turbo | 0.03 | 0.44 | 2.0 | 6.5 | 16 | 34 | 61 | 100 |
| LED current, mA | 0.6 | 6.7 | 31 | 99 | 252 | 555 | 1,100 | 2,000 |

| Turbo after | 5 s | 10 s | 15 s | 20 s | 30 s | 1 min | 2 min | 3 min | 5 min |
|---|---|---|---|---|---|---|---|---|---|
| Light, % | 99 | 96 | 86 | 78 | 58 | 53 | 44 | 40 | 32 |
| range | 99 | 88-98 | 71-96 | 60-90 | 56-70 | 50-57 | 40-48 | 33-43 | 28-35 |
| Head, C | 30 | 33 | 37 | 39 | 42 | 46 | 49 | 50 | 50 |
| Light, sensor reads 5 C low | 99 | 98 | 93 | 84 | 74 | 58 | 51 | 47 | 37 |
| Light, sensor reads 5 C high | 99 | 93 | 77 | 65 | 56 | 47 | 37 | 31 | 23 |

| Ceiling (level 130) after | 10 s | 30 s | 1 min | 2 min | 3 min | 5 min |
|---|---|---|---|---|---|---|
| Light, % | 99 | 97 | 93 | 78 | 68 | 54 |
| range | 99 | 95-98 | 88-95 | 71-86 | 58-73 | 47-61 |
| Head, C | 29 | 36 | 42 | 48 | 49 | 50 |

The sensor's error is not known before the readout of step 6. The readout then picks the
row; that is not a fit. The bench itself shows 28 °C at 25 °C.

## Measured on 2026-12-30

One light, 75 g without and 122 g with the cell, LEDs with dome, new VTC6, Advanced UI. Its
thermal limit was never changed, so it is the default: 45 C (`ui/anduril/config-default.h`,
the ATtiny1634's branch; neither the target nor its vendor overrides it). All recordings
were made at one place without moving anything.

| Recording | What | Starts | Remarks |
|---|---|---|---|
| [steps](data/dm11b-2026-12-30-steps.csv) | seven steps up, six down, then 17 s of turbo | turbo at 100.1 s | warm: 32 C, had been on before. Step 1 is below the sensor's resolution |
| [cooldown](data/dm11b-2026-12-30-cooldown.csv) | light off, 29.3 to 25.0 C | | not used for the fit. What came before is unknown |
| [turbo run 1](data/dm11b-2026-12-30-turbo-run1.csv) | 1C, then 2C: **turbo** | 25.4 s, off at 597 s | two values removed, 145.0 and 145.5 s after the start: a hand in the beam |
| [turbo run 2](data/dm11b-2026-12-30-turbo-run2.csv) | the same **turbo** again, opened only after the prediction was committed | 136.3 s, off at 762 s | not used for the fit. Head cooled actively before, then left to warm up to 24.6 C |
| [ceiling run 1](data/dm11b-2026-12-30-ceiling-run1.csv) | 2C from off for 3.5 s by mistake, off, then held up to the ceiling: **level 130** | 37.8 s, off at 493 s | the scenario repeats these clicks |

The head's sensor was taken off at the end: ignore what follows. The column `ambient_c` rises by up to
5 C during a run. That may be the room or the lamp warming the sensor.

**The light's own sensor reads too low.** It said 26 C when the head had 29.5 C, and 29 C
at about 32 C. The bench says 3 C more than the temperature. So this chip is 5.0 to 6.7 C below
the bench's, if chip and head were equally warm.

### The start model missed

Its prediction above is unchanged. Points of light and C of the head, rms over the run:

| | Turbo run 1 | Ceiling run 1 |
|---|---|---|
| Start model | 11.6, 7.3 | 13.2, 4.2 |
| Start model, its row "sensor reads 5 C low" | 6.4, 3.7 | 5.0, 1.4 |
| Fit | 1.5, 1.6 | 1.5, 0.9 |

The steps were right from the start: 0.44, 2.0, 6.5, 16, 34 and 61 % predicted, 0.44, 2.0, 6.4, 15.9, 33.2 and
60.8 % measured. That confirms the shape of LED curve and dimming, not the current in A.

### Causes

Tested with a copy of plant and regulation that follows the real firmware to about 1 C.
Values are light and head, rms.

| Cause | Evidence | What would have refuted it |
|---|---|---|
| **The sensor reads low** | alone it takes turbo from 11.4, 8.6 to 4.2, 2.7. Without it the fit falls back to 10.7, 8.0 | the light's own readout; it gives the same sign and size |
| **The light fades less with heat**: 0.09 % per C, not 0.22 | read directly from the light before the first step-down, 0.07 to 0.11 % at two levels. With the old value the fit is at 3.7 points in both long runs | a larger loss at the constant level; regulation can only add to it |
| **More heat goes to the air**, and less metal takes part | the cooldown: 399 s time constant. Start model 1.5 C off, fit 0.2 C, without having been fitted to it | a slower cooldown |

Heat capacities alone do not explain it (10 points, 9 C).

**Tested and not adopted:**

- *Converter loss elsewhere than on the board.* Any share from 0 to 1 fits about equally well once
  the other values follow. Not determined.
- *A resistance before the converter*, its heat on board, head or body: no gain.
- *Loss that grows with the square of the current:* the best of these, but small. It leaves
  two thirds of the miss below, so the model stays as simple as it was.
- *Loss to the air from the body instead of the driver:* no gain together with the
  existing path, clearly worse in its place.

### Fit

One set for all three recordings, no factor between them.

| Value | Fit | About equally good | Determined? |
|---|---|---|---|
| Head | 17 J/K | 14 to 19 | yes, together with the current |
| Driver board | 4.5 J/K | 4 to 6.5 | yes, together with the current |
| Head to board | 0.78 W/K | 0.5 to 0.9 | roughly |
| Board to air | 0.195 W/K | 0.16 to 0.22 | together with the body |
| Body | 31 J/K | 27 to 45 | together with the loss to the air |
| Head to body | 0.30 W/K | 0.26 to 0.40 | roughly |
| Error of this light's sensor | -6.5 C | -4.0 to -6.7 | not by the curves; the readout says -5.0 to -6.7 |
| LED current | 2.0 A, kept | 1.8 to 2.2 | **no** |
| Efficiency | 0.90, kept | 0.85 to 0.93 | no |

| LED current | Head | Board | Body | Head to board | Board to air | Head to body | Turbo | Ceiling |
|---|---|---|---|---|---|---|---|---|
| 1.8 A | 14.4 | 4.3 | 31 | 0.65 | 0.167 | 0.26 | 1.8, 1.4 | 1.8, 1.1 |
| 2.0 A | 16.8 | 4.5 | 31 | 0.78 | 0.194 | 0.30 | 1.7, 1.4 | 1.6, 1.1 |
| 2.2 A | 18.7 | 5.2 | 34 | 0.85 | 0.219 | 0.33 | 1.5, 1.3 | 1.6, 1.2 |

The bench with the real firmware, scenarios `dm11b-turbo-run1.json` and `dm11b-ceiling-run1.json`:

| Turbo run 1, after | 5 s | 10 s | 15 s | 20 s | 30 s | 1 min | 2 min | 3 min | 5 min | 7 min | 9 min |
|---|---|---|---|---|---|---|---|---|---|---|---|
| Light, real, % | 100 | 99 | 94 | 86 | 82 | 71 | 56 | 49 | 39 | 32 | 29 |
| Light, start model, % | 99 | 96 | 86 | 78 | 58 | 53 | 44 | 40 | 32 | 26 | 21 |
| Light, fit, % | 100 | 98 | 94 | 89 | 82 | 69 | 57 | 50 | 38 | 31 | 28 |
| Head, real, C | 29.3 | 33.8 | 37.6 | 40.5 | 44.7 | 52.5 | 58.0 | 59.5 | 59.1 | 57.4 | 56.1 |
| Head, start model, C | 29.5 | 33.4 | 36.6 | 39.0 | 41.8 | 45.5 | 48.6 | 49.6 | 50.1 | 50.5 | 50.5 |
| Head, fit, C | 29.7 | 33.7 | 37.1 | 39.9 | 44.0 | 50.9 | 54.9 | 56.9 | 58.2 | 57.3 | 56.1 |

| Ceiling run 1, after | 5 s | 10 s | 15 s | 20 s | 30 s | 1 min | 2 min | 3 min | 5 min | 7 min |
|---|---|---|---|---|---|---|---|---|---|---|
| Light, real, % | 99 | 99 | 99 | 99 | 99 | 98 | 97 | 90 | 68 | 56 |
| Light, start model, % | 100 | 99 | 99 | 98 | 97 | 93 | 78 | 68 | 54 | 44 |
| Light, fit, % | 100 | 100 | 100 | 99 | 99 | 99 | 98 | 91 | 69 | 59 |
| Head, real, C | 29.6 | 31.3 | 33.0 | 34.3 | 36.8 | 42.5 | 50.4 | 55.0 | 57.0 | 55.8 |
| Head, start model, C | 27.2 | 29.1 | 30.9 | 32.6 | 35.5 | 41.9 | 48.0 | 49.1 | 50.1 | 50.6 |
| Head, fit, C | 29.9 | 31.7 | 33.3 | 34.8 | 37.4 | 43.2 | 50.7 | 55.3 | 57.8 | 57.5 |

![The long runs, start model and fit](dm11b-fit.png)

Run 2, on the right, was compared later; there the blue line is the frozen prediction.

**Still open:**

- **In turbo the head is up to 3.3 C too cold in the bench, from about 45 to 210 s.** At the ceiling it is up to
  2 C too warm late in the run. With the measured light as input, the head fits both runs to 0.5 C only if the
  heat grows clearly faster than the current. Where that heat comes from, the data do not say.
- The temperature on the head has one sensor and no second reading to check it.
- When the watchdog's ticks fall relative to the click changes the light at 15 to 60 s by up to 3 points, in the
  bench as in the light. Two runs cannot agree better than that.

### Prediction for turbo run 2

Written down before anyone compared run 2 with the bench, and not to be changed. Full cell, head
24.6 C, surroundings 23.3 rising to 27.7 C (the course of run 1, scaled), 1C, 2 s, 2C, 10 minutes. Scenario
`dm11b-turbo-run2.json`, all values in
[`data/dm11b-turbo-run2-prediction.csv`](data/dm11b-turbo-run2-prediction.csv).

| Turbo after | 5 s | 10 s | 15 s | 20 s | 30 s | 1 min | 2 min | 3 min | 5 min | 7 min | 9 min |
|---|---|---|---|---|---|---|---|---|---|---|---|
| Light, % of 1 s | 100 | 99 | 93 | 86 | 84 | 74 | 57 | 51 | 40 | 33 | 30 |
| Band | 99-100 | 96-100 | 89-100 | 84-96 | 73-88 | 64-79 | 54-60 | 47-55 | 36-43 | 30-36 | 26-33 |
| Head, C | 29.4 | 33.4 | 36.8 | 39.4 | 43.5 | 50.8 | 55.5 | 57.2 | 58.6 | 57.8 | 56.3 |
| Band | 28-32 | 32-37 | 35-40 | 38-43 | 42-47 | 48-56 | 53-60 | 55-62 | 56-61 | 56-60 | 54-59 |

The band covers 28 other sets that fit nearly as well, each at ten positions of the ticks, plus
1.5 points and 1.5 C for the scatter between two runs. From 30 to 300 s its upper side for the
head is up to 1.8 C wider, for the miss above. Expected: the head 2 to 3 C warmer than the bench at 1 to 3 min.

**The model is refuted if one of these fails.** Light in percent of its value 1 s after turbo
starts, every second from 1 to 570 s:

1. The light first falls below 90 % between 13 and 25 s.
2. No undershoot: after 30 s it never rises by more than 4 points above its lowest value so far.
3. It is 64 to 80 % at 1 min, 50 to 63 % at 2 min, 34 to 46 % at 5 min and 24 to 35 % at 9 min.
4. The head peaks at 56 to 62 C, between 150 and 400 s, and is at least 1 C cooler at 560 s.
5. Against the prediction: light at most 3.5 points rms, head at most 2.5 C rms.

Run 1 passes all five. The start model fails criteria 3, 4 and 5, with and without its sensor 5 C low.
Run 2 repeats run 1, so this checks that the light repeats itself and that the fit is not
an accident of one run. It does not check other cells, levels or temperatures.

### Turbo run 2: the prediction held

All five criteria passed. No value of the model and nothing in the prediction was changed afterwards.

| Criterion | Limit | Real light |
|---|---|---|
| 1. Light below 90 % | 13 to 25 s | 16 s |
| 2. Largest rise after 30 s | 4 points | 0.1 points |
| 3. Light at 1, 2, 5 and 9 min | 64-80, 50-63, 34-46, 24-35 % | 74, 56, 38, 29 % |
| 4. Head peak; at 560 s | 56 to 62 C at 150 to 400 s; at least 1 C less | 58.2 C at 222 s; 3.9 C less |
| 5. rms over 1 to 570 s | 3.5 points, 2.5 C | 1.3 points, 1.3 C |

| Turbo after | 5 s | 10 s | 15 s | 20 s | 30 s | 1 min | 2 min | 3 min | 5 min | 7 min | 9 min |
|---|---|---|---|---|---|---|---|---|---|---|---|
| Light, predicted, % | 100 | 99 | 93 | 86 | 83 | 74 | 57 | 51 | 40 | 33 | 29 |
| Light, real, % | 99 | 98 | 90 | 85 | 83 | 74 | 56 | 49 | 39 | 32 | 29 |
| Head, predicted, C | 29.4 | 33.4 | 36.8 | 39.4 | 43.5 | 50.8 | 55.5 | 57.2 | 58.6 | 57.8 | 56.3 |
| Head, real, C | 28.5 | 32.6 | 36.2 | 38.7 | 42.7 | 51.1 | 56.6 | 57.7 | 57.4 | 55.9 | 54.5 |

None of the 68 listed points lies outside the band, for light or head. Runs 1 and 2 differ by
1.3 points and 1.6 C rms from each other, so the model is as close to run 2 as run 1 is.

**Two things did not go as expected.** The head was to be 2 to 3 C warmer than the bench at 1 to 3 min, as in
run 1; it was at most 1.4 C warmer. So about half of that miss was scatter between runs, and it was right not
to add a heat source for it. And from 6 min on the head was 1.7 to 1.9 C cooler than the bench. In run 2 the light
went from 1C to turbo after 5 s, not 2 s, at 6 % of the light, so it matters little.

**What this does not show:**

- **Run 2 repeats the conditions of run 1**, which was in the fit. Any model that fits run 1
  comes close to run 2.
- **Other cell voltages, cold surroundings and turbo from a warm light for more than 17 s** are not checked.
- **The LED current is not measured.** 2.0 A comes from forum posts; 1.8 and 2.2 A fit as well.
- **The converter's efficiency** and the place of its loss are not determined.
- It is one light, with one cell.

`TestDM11BMeasured` repeats the comparison with both turbo runs and the ceiling run at listed times, within
7 % of the light and 1.5 C, the limits of the X4, and the five criteria for run 2. The light has no
misses. The head misses in run 1 from 60 to 240 s, in run 2 from 360 s on, at the ceiling at
420 s; the test lists them and fails when one no longer misses. It fails with the start values.

```sh
build/asil run docs/hardware-checks/dm11b-turbo-run1.json --target hank/noctigon-dm11/boost --trace build/dm11b-run1.ndjson
bin/luxlog.py compare docs/hardware-checks/data/dm11b-2026-12-30-turbo-run1.csv build/dm11b-run1.ndjson
```

The other recordings: `dm11b-ceiling-run1.json`, `dm11b-steps-run1.json`, `dm11b-turbo-run2.json`.
