# Design

## Context

See proposal.md for the reason. Templates are the D4v2 (same chip, last light added), the
D4K (same chip, same dithering) and the X4 Stellar (boost driver). The page for the real
light is `docs/hardware-checks/dm11b.md`.

Marks used below: **sourced** (a named source says it), **measured** (in the trial or on
hardware), **estimate** (nobody measured it for this driver).

"This light" means the target 0273 with four LEDs. The host it sits in is not known.

## Trial run

Done on 2026-12-30 in a throwaway copy, lock commit `3e80e02`, unmodified image
(sha256 `45e5ad95…`, the same in both emulators). The code is kept as `build/trial.diff`
in the worktree (not committed).

| Step | yasimavr | simavr |
|---|---|---|
| Build, repo as it is | fails: `arch` is looked up only in the target's own directory | same |
| Build with the lookup in parent directories, one board line | boots, no emulator change | same |
| D4v2's 12 scenarios, first run | 37 checks pass, 2 fail, 12 do not apply | same |
| The two that failed | `aux_chatter` (known bug, 17 changes in 60 s); `thermal_regulation` (46 °C at 480 s, the D4v2's limit is 45) | same |
| With known issue, two replays, `max_c = 48` | 40 pass, 1 known, 0 fail; both replays pass | same |
| Time without / with replays | 69.5 s / 145 s | 41.8 s / about 90 s |
| Voltage at 2.8, 2.9, 3.3, 3.7, 4.2 V; temperature at 28 and 63 °C | within the D4K's limits | same |
| Mean of the real OCR1A against the level variable, levels 1, 30, 70, 150 | at most 0.01 % off | same |

- `asil compare`: all 12 scenarios agree. Largest difference 0.1 ms, median at most 1 us,
  1 % of the tolerance; 24 s.
- **Other five lights:** `plant-lvp` and `plant-thermal` byte-identical with and without
  the trial's plant changes. All e2e tests outside the golden group pass.
- Suite and goldens were also recorded with the plant code of `main`, so with data
  files only. 3,997 lines of goldens.

**Not measured:** currents, lumens and temperatures of a real light; CI times of this
light; the distance of each button press from the watchdog ticks.

## What the firmware uses

| Part | This light | Status |
|---|---|---|
| Level | 15 bit on OCR1A (PB3), dithered in the overflow interrupt of timer 1 | as the D4K, one channel; board line |
| PWM period | ICR1 fixed at 255. The dynamic period is commented out (`#if 0`) | nothing to do |
| Op-amp enable, boost enable | PB0, PC0 | plain outputs, reported already |
| Battery | ADC6 with divider, slope 1046 | as the D4K |
| Switch, RGB aux, button LED | PA7; PA5, PA4, PA3; PA2 | as the D4K |
| Temperature, watchdog, EEPROM, sleep | | as the D4K |

**Interrupt load.** The CPU runs at 4 MHz at all levels but the lowest two, so timer 1
overflows at 7.84 kHz. The interrupt takes about 63 cycles (counted in the disassembly),
12 % of the CPU. That is why this suite needs 70 s where the D4v2's needs 53 s.

**Enable order (from the source and the trace).** On: level, OCR1A, overflow interrupt,
then PB0, then PC0 1 us later. No delay in the firmware. The interrupt is on about 68 us
before the enables. Off: interrupt, level and OCR1A first, then PB0 and PC0, 1 us apart.
The plant treats the light as off unless both enables are on. A real converter needs time
to start; how long is unknown and is not modelled. Forum reports of a flash when turning
on at the lowest level (another light with this firmware) are not modelled either.

## Decisions

### D1: No emulator change; one datasheet test for the one new chip function

The firmware writes 0 to TCNT1 in mode 10 when it turns on or off, while it uses the
overflow interrupt of that timer. The D4v2 writes there too, but has no such interrupt, and
its `dyntop.c` checks only the counter, not the flag TOV1. New program `tcnt1.c`, as
`tcnt0.c` for timer 0.

Both emulators set TOV1 at once at that write, and their readings are equal to 8 clocks
(measured in the trial). The datasheet's wording leaves the flag open, as for TCNT0: the
test names the chapter, and the README lists it as open. Everything else is used by a
light in the bench already and has its test.

### D2: The plant averages by using the level variable

The bench reports the 15-bit level (`ch1_dsm_lvl`) as `pwm.main`, not the dithered
register. The plant gets the mean without filtering. That is right only if the mean of
OCR1A equals the variable; a test with `--raw-pwm` checks it in both emulators (trial:
at most 0.01 % off).

### D3: The existing boost driver type covers this light

`dac-ranges` computes `code / 2^bits × vref × scale / rsense` and has the power balance,
the input limit, the low-voltage behaviour and the losses. This light fits with:

| Key | Value | Meaning |
|---|---|---|
| `data_ch`, `bits` | `pwm.main`, 15 | the PWM is the DAC |
| `vref_ch`, `vref_v` | `reg.icr1`, 255 → 1.0 | stand-in: the period never changes |
| `scale`, `rsense_ohm` | 0.1004, 0.05 | chosen so that level 150 gives 2.0 A; only the ratio counts |
| `enable` | PB0, PC0 | op-amp and boost |

`linear-pwm` does not fit: it has no boost converter.

**Alternative:** a new type `boost-pwm`, about 60 lines with validation and tests. The
trial had one: the turbo trace is equal except for four current values that round
differently in the second decimal. It reads better and gives nothing more. Rejected; the
comment in the light model explains the stand-in. The other lights then cannot change,
because no plant code changes.

**What may need code later:** a resistance between cell and converter, with a share of
its heat in the body, as the D4v2 needed. The boost type has none. About 25 lines plus
tests, only if the fit fails without it (Q5).

### D4: Plant values

| Value | Start value | Status |
|---|---|---|
| LEDs | 4 in series, about 12 V | **sourced** for the four-LED boost lights of this maker: maker's statement quoted in the forum (4 × XP-L HI, 2 A each), several posts, "12V" in the old target name. For a light with other LEDs it can differ (3.6 A at 6 V for a B35AM) |
| LED current at level 150 | 2.0 A | **sourced** nominal, not measured. Range 1.8 to 2.2 A (**estimate**; one post says 1.8 to 1.9) |
| Current by level | proportional to the 15-bit level | from the circuit, **estimate**: an op-amp offset would show at the lowest levels |
| Efficiency | 0.90, constant | **estimate**. The maker's statement says 90 to 95 %. Range used 0.85 to 0.93 |
| Input current limit | 12 A | **estimate**, not reached above about 3 V |
| Low cell | full current down to 2.5 V, off at 2.3 V | **estimate**. Reports disagree: one unit did not light at 3 V, another did |
| LED curve | D5 | mixed |
| Heat capacities and paths | the D4v2's fit: head 19 J/K, driver 4.1, body 87 (the D4v2's 90, less 3 g); 0.25, 0.073, 0.31 W/K | **estimate**: fitted for another light, 78 g with four LEDs and the same cell. A light with this driver weighs 75 g, so at most 68 J/K without and 115 J/K with the cell; here 110. The X4's values belong to more metal |
| Cell | `sony-vtc6` | as for the D4v2 |

**Input current** follows from power: LED power / efficiency / cell voltage. It rises as
the cell sags: 6.7 A at 4.04 V in turbo; near the end of the cell 11.5 A, until the
converter gives up at 2.3 V and the firmware steps down (trial, `plant-lvp`).

**Where the losses go** (turbo, trial):

| Part of the 27 W from the cell | Goes to | Status |
|---|---|---|
| about 17 W, LED heat | head | follows from the LED curve |
| about 7 W, light | leaves the light | **estimate** (290 lm per optical watt) |
| about 2.7 W, converter loss | driver board, next to the sensor | **guess**: all of it on the board. The inductor and the switch sit there, but how much the sensor sees is unknown |
| springs, wires, contacts | not modelled | **guess** that it is small: at 30 mΩ about 1.5 W, which belongs to the body |

**The D4v2 lesson applies, but less.** There the wrongly placed heat was larger than the
LEDs' share at the sensor. Here the converter loss is a tenth of the power. It still
matters: with 0.85 instead of 0.93 the time until turbo falls to 90 % changes from 17 to
9 s:

| Changed value (25 °C, full cell) | Light at the start | Input | Light falls to 90 % after | Light at 60 s |
|---|---|---|---|---|
| start values | 2,091 lm | 6.7 A | 13.5 s | 53 % |
| 2.2 A | 2,258 lm | 7.5 A | 11.6 s | 51 % |
| 1.8 A | 1,936 lm | 6.0 A | 14.2 s | 57 % |
| efficiency 0.85 | same | 7.1 A | 9.5 s | 50 % |
| efficiency 0.93 | same | 6.5 A | 16.8 s | 56 % |
| 30 mΩ before the converter, 3/4 of its heat in the body | same | 7.1 A | about 12 s | 56 % |
| the X4 Stellar's heat values | same | 6.7 A | about 50 s | 87 % |

So the host decides most, then the efficiency. Efficiency and heat path cannot be told
apart from light and head temperature alone; without a usable current reading the fit
fixes the efficiency at 0.90 and says so.

### D5: LED data

New file `nichia-519a-sm503.toml`. `nichia-519a.toml` (datasheet, up to 2.4 A) is used by
the D3AA and the D4K and stays unchanged.

| Value | Source | Status |
|---|---|---|
| Flux and forward voltage, 0.2 to 4 A | koef3, budgetlightforum.com/t/223258, 2024-03-14: 519A sm503, 5000 K R9080, with dome, copper board, 25 °C | **sourced**, read from the chart. 2.0 A: 616 lm, 3.055 V |
| Same source, text | 698 lm at 2.2 A, the chart shows 666 | text and chart differ by 5 %; only the shape is used |
| Cross-check | 605 lm at 2 A, quoted from another test (budgetlightforum.com/t/220557) | **sourced**, second hand |
| Loss with temperature | 0.0022 per K, from the same test's 85 °C value | **estimate** (luminance, not flux) |
| Optic | × 0.85 | **estimate** |
| Domed or not | domed assumed. Without a dome about 20 % less light (same test) | **unknown** for the light to be measured |

Absolute lumens stay an estimate. The measurement gives only ratios within a recording,
and the steps check the shape.

### D6: Suite

- The D4v2's twelve scenarios with this light's levels. Default steps are
  10, 30, 50, 70, 90, 110, 130.
- Goldens for boot, on-off, smooth and stepped ramp, turbo, battery check, lockout, aux
  configuration. None depends on the plant.
- `plant-thermal` at 35 °C with `max_c = 48`, the D4K's limit. The driver peaks at
  50.2 °C and is at 45.8 °C at 480 s, so 2.2 °C both ways. With the bug of the replay it
  is at 79.5 °C and rising. With the X4's heat values the peak would be only 48.6 °C: if the
  fit goes there, the ambient temperature has to change, not the limit.
- `aux_chatter` is a known issue, as on the other lights with this firmware part.
- Replays: `dm11b-aux-chatter-canary`, `dm11b-therm-stepdown-floor`.
- All tolerances as on the D4v2. No `level_settle_us` was needed.

### D7: Measure without flashing

| Firmware on the light | Same levels and regulation as the bench? |
|---|---|
| r2026-12-11 | **yes**. The official hex equals a build of the lock commit, byte for byte, when both carry the same version text. The source differences are hooks that are empty on AVR, and other lights |
| r2026-10-26, r2026-09-12 | yes. Both builds are identical to each other. In the bench: same 216 level changes in `plant-thermal`, at most 1 us apart (r2026-10-26) |
| r2026-08-12, r2025-07-07 | yes, same changes, at most 0.35 and 1.5 ms apart |
| r2023-12-03 and between | same ramp table and limits in the source; not run |
| older, or newer than r2026-12-11 | unknown: compare the sources first |

For the three older releases the bench ran the lock commit with the shared code and the
target files of that release put back.

The light to be measured is expected to run r2026-12-11, freshly installed. The date was
not read out yet, so reading it is the first step of the page.

**Settings that matter**, and what a factory-fresh light has:

| Setting | Default | Matters for | Check without changing it |
|---|---|---|---|
| UI mode | Simple UI | **no turbo in Simple UI**: 2C while on gives level 130 | 3C, then 2C while it blinks: a temperature readout means Advanced UI |
| Ramp style | smooth | steps recording | hold from off: steps or smooth |
| Ceiling | 130 in both UIs | ceiling run | hold to the top is as bright as 2C from off |
| 2C style | 2C while on = level 150 | turbo | brighter than the ceiling |
| Thermal limit | 45 °C | every long run | **cannot be read.** Assume 45 unless somebody changed it |
| Temperature calibration | none. Only a factory reset calibrates, and it assumes 21 °C | start of step-down | readout after an hour of rest against a room thermometer. The error goes into `sensor_offset` of the scenarios |

Leaving the Simple UI (10H) and changing the ramp style (3C while on) are needed for the
runs. Both change a setting; both can be put back.

### D8: Size, effort and CI time

| Part A, without the measurement | Lines |
|---|---|
| Build script, board line | 8 |
| `tcnt1.c` | 45 |
| Light model, LED file | 95 |
| Suite manifest, known issue, replays, patch | 120 |
| e2e tests | 140 |
| README, measurement page, workflow | 140 |
| **Sum** | **about 550** |
| Scenarios, goldens | 280, 4,000 |
| **Part B:** scenarios of the runs, test, fit, documentation | **about 300**; 25 plus tests more if Q5 needs it |

Machine time of part A: about 25 min for one full gate on this machine (six suites on
their backends, five comparisons, e2e), needed two or three times.

CI, from the run of 2026-12-30 on `main` (`test` 574 s, `e2e-golden` 467 s, D4v2 suite
235 s, comparisons 72 to 87 s) and local times. All **estimates**:

| Job | Now | Expected |
|---|---|---|
| `sil`, new entry | | 4 to 5 min |
| `compare`, new entry | | 1.3 to 1.5 min |
| `e2e-golden` | 467 s | 520 to 540 s |
| `test`, part A | 574 s | 590 to 610 s |
| `test`, part B | | 620 to 670 s: **can pass the ask limit of 11 min** |

To stay small, this light gets no test of 16-bit arithmetic (10 s): that is a property of
chip and compiler, and the D4K covers it. For part B see Q6. The e2e timeout is 20 min.

### D9: Two parts

Part A needs no light. The measurement does not need part A. The fit (part B) needs both.
No golden depends on plant values, so the fit changes none.

### D10: Stop and ask

- **[user OK]** before part A, before goldens are recorded, before push and PR, before merge.
- A trace or golden of another light changes.
- The emulators differ and the datasheet does not settle it, or a tolerance would have to
  be wider than the D4v2's.
- The cause of a deviation is unknown. No value is added to the model only because it fits.
- The light reports another number than 0273, or a date outside the table in D7.
- The frozen prediction for the held-out run fails.
- `test` takes more than 11 min in CI.

## Implementation of part A

2026-12-30, local. Differences from the plan above:

- **Start prediction:** committed before any recording was opened. Steps, ceiling and turbo in
  `docs/hardware-checks/dm11b.md` and `data/dm11b-*-prediction.csv`, with ranges and with the
  sensor 5 °C off either way.
- `plant-thermal`: 50.2 °C at the peak and 45.9 °C at 480 s, with the body at 87 J/K.
- Button presses: 432 checked in both emulators, the closest 4.04 ms from a tick. None moved.
- The datasheet (12.6.3) advises against writing 0 to TCNT1 while it counts down. The firmware
  does: in the ten scenarios without a plant, 76 of 159 writes (25 when turning on, 51 when
  turning off), the same in both emulators. It writes whenever the light turns on or off, without
  looking at the direction. Both emulators then set TOV1 at once and count up from 0, as
  `tcnt1.c` checks; neither models a missed compare match. The datasheet names a consequence only
  for a write of TOP: the counter runs on to 0xFFFF. If the same held at 0, one period would last
  up to 16 ms at 4 MHz. That is a guess; only a chip can tell. Emulators unchanged.
- Goldens: recorded on 2026-12-30 after approval, 3,997 lines, equal to the trial recording.

## Implementation of part B

2026-12-30, local. Details and tables: `docs/hardware-checks/dm11b.md`.

- **The start prediction failed:** turbo run 1 missed by 11.6 points and 7.3 C rms. Its row for a
  sensor that reads 5 C low, which is what the light's own readout says, missed by 6.4 and 3.7.
- **Causes, each checked against something outside the fit:** the light's sensor reads 5.0 to 6.7 C low
  (its own readout); the LEDs fade by 0.09 % per C and not by 0.22 (read from the light at a constant
  level); more heat goes to the air, and less metal takes part (the cooldown recording, not fitted).
- **Result:** one set for all three recordings. Turbo 1.5 points and 1.6 C rms, ceiling 1.5 and 0.9, in
  the bench with the real firmware.
- **Heat values far from D4's start:** body 31 J/K, board to air 0.195 W/K, head to board 0.78 W/K. The
  D4v2's were no good guess for this light and place.
- **Q5, no resistance added:** it was tried with its heat on board, head and body, without a gain. No
  plant code changed, so the other lights cannot change.
- **Unknown:** in turbo run 1 the head gets up to 3.3 C warmer than in the bench. Run 2 shows that about half
  of this is scatter between runs. A loss that grows with
  the square of the current explains a third of it at best. As D10 asks, nothing was added to
  hide it: the times are listed as misses in the test.
- **Not determined:** LED current (1.8 to 2.2 A fit alike, the heat values follow), efficiency, and where the
  converter's loss goes.
- `plant-thermal`: 49.2 C at the peak, 45.3 C at 480 s; ambient and limit unchanged.
- **Turbo run 2:** its prediction was committed before anyone who fitted had seen that recording. All five
  criteria held: 1.3 points and 1.3 C rms. It repeats run 1's conditions, so other cells,
  temperatures, the LED current and the efficiency stay unchecked.

## Questions for the owner

| | Question | Recommendation |
|---|---|---|
| Q1 | Start part A before the measurement? | Yes. It needs no light and gives the predictions for the page |
| Q2 | Which host is it, what does it weigh, are the LEDs domed? | Weigh it and look; the host decides the heat values more than anything else. Host names stay out of the repo |
| Q3 | Accept 4 in series and 2.0 A without measuring them? | Yes, marked as sourced, not measured. Ratios of light and the cooling do not need the exact value |
| Q4 | Reuse the existing driver type, or a new `boost-pwm`? | Reuse: no plant code, no risk for the other lights |
| Q5 | Resistance between cell and converter from the start? | No. Only if the fit misses and the voltage readings point to it |
| Q6 | `test` near its limit in part B? | Decide on the numbers after part A. If it is above 10 min then, move the tests against real recordings into a job of their own; do not raise the limit |
| Q7 | Goldens: 8 files, 4,000 lines | Yes, as for the other lights; shown as a table first |
| Q8 | Flash anything? | No, if the date is in the table of D7 |

## Risks / Trade-offs

- [LED arrangement or current differ in this light] → light in percent of turbo hides it; the
  model says "not measured". A clamp reading would be a rough check only.
- [Efficiency and heat path cannot be separated] → efficiency stays fixed, and the page says so.
- [Fit to one light and one cell] → a second run that was not used checks it.
- [Low-cell behaviour is a guess] → `plant-lvp` tests the firmware's reaction, not the converter.
- [Stand-in for the DAC confuses a reader] → comment in the light model, a unit test for level 150.
- [Heat values far from the D4v2's after the fit] → margins of `plant-thermal` are checked again (D6).
