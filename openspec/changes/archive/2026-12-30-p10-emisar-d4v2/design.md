# Design

## Context

See proposal.md for the reason. The D4K (same chip) and the D4S (same kind of
driver) are the templates. The procedure for the real light is in
[`docs/hardware-checks/d4v2.md`](../../../docs/hardware-checks/d4v2.md).

## Trial run

Done on 2026-12-28 in a throwaway copy, on the lock commit `3e80e02`, with the
unmodified image (sha256 `57b3edcb…`, the same in both emulators) and the D4K's
scenarios. The code of the trial is kept as `build/trial.diff` in the worktree
(not committed).

**Measured in the trial:**

| Step | Result |
|---|---|
| Board line only, yasimavr | refuses to start: "cannot measure the battery by vcc-0.17" |
| Board line only, simavr | runs, but `dbg.voltage` is 8 (0.16 V) at 3.7 V: its attiny1634 has no ADC channel 13 |
| Battery by supply voltage added to both | 2.9, 3.3, 3.7 and 4.2 V read exactly so in both, at 25 and 60 °C |
| Suite, both emulators | 37 checks pass, 2 fail: `aux_chatter` (the bug known from the D4K) and `thermal_regulation` ("inconclusive", see D6) |
| `asil compare`, simavr as it is | 11 of 12 scenarios differ, by 11 to 198 ms |
| Test of timer 1 with a changing ICR1 | yasimavr counts up and down as the datasheet says; simavr counts on past TOP |
| simavr with a trial patch for that | all 11 readings equal to yasimavr's; all 12 scenarios agree within 0.1 ms, median at most 1 us |
| D4K with all trial changes | suite and goldens pass in yasimavr, suite passes in simavr, comparison as in the README |
| Thermal bug re-created (floor at level 130) | MCU at 70 °C after 90 s and still rising, so a replay can find it |
| Time on this machine | suite without replays 53 s in yasimavr, 34 s in simavr (D4K with its replays: 117 s and 71 s) |
| `hank/noctigon-kr4` (0211) with only a board line | one scenario (stepped ramp) gives the same number of level changes, last change and voltage in both emulators |
| `emisar-d4v2/219`, `emisar-d4v2/nofet`, `kr4/nofet`, `kr4/boost` | do not build: `bin/build-fw.sh` looks for `arch` only in the target's own directory |

**Not measured, only estimated:** every current, lumen and temperature of the
plant (D5), the CI times (D9), and everything about the real light.

## What works unchanged and what is missing

| Part | D4v2 | Status |
|---|---|---|
| Switch | PA2, pin change interrupt of port A | board line only |
| RGB aux | PA5, PA4, PA3, as on the D4K | unchanged |
| Button LED | PA1 (D4K: PA2), off/low/high through DDRA, PORTA, PUEA | registers are reported and in the goldens; no check decodes it, as on the D4K |
| 7135 and FET | OCR1A (PB3), OCR1B (PA6), no interrupt dithers them | reported today only with `--raw-pwm`; must be normal outputs for this light |
| Period | ICR1, 255 to 4095 by level | **missing** in simavr and in the plant |
| Battery | 1.1 V reference against VCC, plus 0.17 V, slope 1027 | **missing** in both programs; the ADC channel is missing in simavr |
| Temperature, watchdog, EEPROM, sleep, clock | as on the D4K | unchanged |

## Goals / Non-Goals

**Goals:** the unmodified 0113 image in both emulators; every chip feature that is
new to the bench checked against the datasheet; a light model that says which
values are measured; a procedure that cannot flash a wrong target by accident.

**Non-Goals:** other D4v2 drivers, a resistive FET model (D5), a check for the
button LED, brown-out.

## Decisions

### D1: Two chip features, each with a datasheet test

Datasheet: Atmel-8303H.

| Feature | Test program, both emulators | Expected |
|---|---|---|
| ADC channel 13, 1.1 V against VCC (tables 19-3, 19-4) | `vcc.c`: conversion at several supplies | 1.1 × 1024 / VCC, rounded down |
| Change of reference between battery (VCC) and temperature (1.1 V) | exists: `adcref.c` | 25 ADC clocks, then 13 |
| Timer 1, phase-correct, TOP in ICR1 (table 12-5 mode 10, 12.8.4) | `dyntop.c`: TCNT1 at fixed cycles with TOP 2000, then TOP lowered and raised in both directions | up to TOP and down again; TOV1 every 2 × TOP clocks |
| Write of 0 to TCNT1 in that mode | in `dyntop.c` | counts up from 0 |

`dyntop.c` avoids a TOP below the counter while it counts up. The firmware avoids
it too: it waits until the counter is 32 below the new TOP.

simavr has no mode 10 at all, so its counter runs to 65535. That is also why it
raises no overflow interrupt of timer 1, which the README lists as a gap. The
patch closes both; the gap leaves the list, and the test that expects it changes.

**Alternative:** leave simavr alone and list the differences. Rejected: 11 of 12
scenarios differ, so the comparison would say nothing.

**Open, only a real chip can tell:** table 19-4 asks for 1 ms of settling after
switching to the 1.1 V channel. The firmware drops one conversion of 0.4 ms and
uses the next. No emulator models this. The voltage check on the real light
(battery check against a multimeter) shows whether it matters.

### D2: Only target 0113 now; other drivers are a decision after identification

Sources: this fork's `MODELS` and `hw/`, the shop page and forum threads listed in
`docs/hardware-checks/d4v2.md`. "Confirmed" means that a source names driver and target
together.

| D4v2 variant | Target | Chip, pads | Confidence |
|---|---|---|---|
| FET+1 (one 7135 and a FET), LEDs such as SST-20 or XP-L HI | 0113 `hank-emisar-d4v2` | attiny1634, 4+2 | confirmed: hwdef, forum |
| FET+1 with 219 LEDs | 0114, FET limited to 65 % | attiny1634, 4+2 | confirmed: hwdef, forum |
| FET+1 board without FET use, 350 mA at most | 0115 | attiny1634, 4+2 | target confirmed; whether such a light was sold is unconfirmed |
| Linear, or linear + FET ("D4v2.5") | 0211 `hank-noctigon-kr4` | attiny1634, 4+2 | confirmed: the header of the KR4 target names the D4v2.5, forum |
| Linear without FET (E21A, 219B) | 0212 | attiny1634, 4+2 | confirmed: same sources |
| Linear with reduced FET | 0213, 0214 | attiny1634 | a D4v2 with it is unconfirmed |
| Two channels (tint ramp) | 0135 or 0215; they differ in the switch pin | attiny1634 | sold; which target is **unconfirmed** |
| Older boost driver, purple board | 0216 or 0273 | attiny1634, 4+2 | the light exists; target **unconfirmed** |
| Lume X1 boost driver, sold today | 0281 to 0284 | avr32dd20, UPDI | the MCU is confirmed; which of the four is **unconfirmed**. Anduril's changelog says 0281 covers "all of Hank's recent Lume X1-based lights", without naming the D4v2 |

The shop page today offers a "standard driver", called "Linear + FET" in its
lumen table, and the Lume X1. **A newly bought D4v2 is therefore probably not a
0113.** The table does not say which target the shop installs.

Whether the light meant here is a FET+1 has to be read out.

If the light has another driver, the emulator part of this change stays useful, but
the light model and the measurement do not. 0211 is then the cheapest next target.

### D3: What a wrong target can do

Derived from the pin tables, not tried:

- 0113 on a linear driver: the button is read from the wrong pin, so the light does
  not react. The regulator is never enabled. A populated FET is driven without the
  limit that the right target has for the LEDs.
- A linear target on a FET+1 board: the switch is on PB2 there, which is not
  connected. The firmware drives PA2 as a button LED, and the button shorts it to
  ground.
- 0113 instead of 0114 on 219 LEDs: full FET current instead of 65 %. A forum post
  warns that a FET target "would instantly kill" delicate LEDs (said about the K9.3).

The programming pins (PB1, PB2, PC1, reset) are the same on all attiny1634 variants,
so a wrong target can be replaced again, unless LEDs or a pin were damaged.

### D4: Battery model from the firmware's own correction

The firmware adds 0.17 V and scales by 1027/1024. The board line takes the inverse,
`vcc-0.17` and slope 1027, as for the D4S. This makes the reading exact by
construction. It is not a measurement of the diode: check it with a multimeter.

### D5: Plant values

`linear-pwm` gets an optional `top_ch`: the duty is `duty_ch` over the value of that
channel. Without it nothing changes.

| Value | Start value | Source |
|---|---|---|
| 7135 channel | 0.35 A | nominal current of a 7135 |
| FET channel | 17 A at most | **estimate**, computed and compared below |
| LED curve | `luminus-sst20-70cri` (new) | LEDs of the light: SST-20, 4500 K, 70 CRI. Shape measured to 6.8 A on a 6500 K one of the same chip and CRI (budgetlightforum.com/t/52520), checked against the datasheet to 3 A. Assumed bins: flux L4, voltage VK, **unconfirmed** |
| Lumens | from the LED curve, times 0.85 for the optic | **estimate**; about 4700 lm at the start of turbo. The shop says 4200 lm for SST-20 with linear + FET; the review measured 2357 to 2604 lm, colour and CRI of its LEDs not noted here |
| Mass | 58 g (shop) or 75 g (review, steel bezel, magnet), without cell; 121 g with cell | sources differ; weigh it |
| Heat capacity of head and driver | 32 and 10 J/K | **estimate**: 0.9 J/(g K), split as on the other lights |
| Head to driver, driver to air | 2.5 and 0.18 W/K | **estimate**, the D4K's |
| Tube and cell as a third store | none at first | added by the fit, as on the X4 |
| Cell | `sony-vtc6` | cell type of the light. Resistance of a new one: 20 mΩ, estimate, agrees with published discharge curves within 20 %. Age and resistance of the cell used: unknown |

**Turbo current from LED and cell.** Full VTC6 at 4.175 V, forward voltage of four
SST-20 at a quarter of the current each:

| Resistance besides the cell's 20 mΩ | Turbo current |
|---|---|
| 0 (upper bound) | 22.9 A |
| 10 mΩ | 19.4 A |
| 18 mΩ | 17.3 A |

The plan first had 14.5 A (trial, the D4S's guess), then 17 A from the review. The
calculation supports 17 A as plausible, and says that more, up to about 20 A, is
possible: the 17.0 to 17.2 A of the review need 18 to 19 mΩ for FET, springs, wires
and the meter, and its author suspected the meter. The start value stays 17 A. At
3.75 V open-circuit voltage the same resistances give 15.1, 12.9 and 11.5 A.

A FET has no current limit of its own: cell, wires and LEDs set the current, and it
falls with the cell. The model takes a constant. The error shows as light that falls
in the measurement while the bench holds it. **Alternative:** a FET channel with a
resistance. It needs current at two cell voltages, so it waits for the measurement
(decision Q5).

**Fit of 2026-12-29, third version, verified for turbo from a full cell.** The table above holds the start values; the
light model now has these. The first fit took level 130 for turbo. The second was fitted to level 130
only, and its frozen prediction for turbo failed (light 13.5 points rms, an undershoot it did not have).

| Value | Start | Now |
|---|---|---|
| FET | 17 A steady | `switched`, `r_ohm` 0.032, `rise_share` 0.04, `r_body_share` 0.75 |
| Head, driver | 32, 10 J/K | 19, 4.1 J/K |
| Head to driver, driver to air | 2.5, 0.18 W/K | 0.25, 0.073 W/K |
| Tube and cell | none | 90 J/K, 0.31 W/K to the head |
| Mass | 58 or 75 g published | 78 g, cell 47 g, weighed |

- **Cause of early step-down and missing undershoot:** the model heated the board of the sensor
  with all losses between cell and LEDs. `r_body_share` moves the part of springs, wires and
  contacts to the body. It is one more fitted value, with a physical reason; without it no set
  fits (tests in `docs/hardware-checks/d4v2.md`). Other lights do not use it.
- **Not needed:** a second delay before the sensor, or more ways for heat to the air.
- **Q5, the FET has a resistance,** but its value is not measured: clamp readings exist only
  without the tailcap. It is fitted within 28 to 50 mΩ and hardly determined.
- **One set of values for all three recordings:** light 1.6 to 3.1 points rms, head 0.8 to 1.4 °C.
  Old and new place of the measurement do not agree fully; the model has no factor for that.
- **`sensor_offset`** is a value of one light and part of its scenarios, not of the model.
- **Run 3 confirmed the frozen prediction:** all five criteria passed, light 1.4 points and head
  1.5 °C rms. It repeats the conditions of run 2, which was in the fit. The currents stay
  unverified, and the head is up to 4 °C too warm at about 7 min.

### D6: Suite

The D4K's twelve scenarios, with these differences:

- `plant-thermal` runs at 35 °C with `max_c = 45`. At 25 °C the estimated light
  peaks at 43.0 °C and ends at 41.3 °C, too close for a check. At 35 °C, with the
  SST-20 and 17 A, it peaks at 47.7 °C and is at 40.4 °C by 480 s: 2.7 and 4.6 °C of
  margin. The trial, with 14.5 A, had 46.4 and 41 °C.
  With the fit (D5) it is 48.4 and 41.4 °C, so 35 °C stays.
- `aux_chatter` is a known issue, as on the D4K, D3AA and X4.
- Replays: `d4v2-aux-chatter-canary` and `d4v2-therm-stepdown-floor`.
- `golden_tolerance_ms`, `settle_us` and the limits of `[compare]` start with the
  D4K's values. `level_settle_us` and `short_us` are measured anew: the wait for
  timer 1 lasts up to 2 × 4095 clocks (1 ms), not 255 us. In the trial no check
  needed more. Measured in the implementation: level and PWM disagree for at most 10 us,
  so there is no `level_settle_us`; a level's registers and `dbg.level` lie up to 257 us
  apart, so `short_us` stays at the D4K's 400.
- Presses keep 4 ms away from the watchdog ticks, by the rule of P8b. 56 button changes
  in 11 scenarios were 3.94 to 3.97 ms after a tick and moved by 4 ms.

### D7: Two parts, the first without the light

Part A (tasks 1 to 6) needs no light. Part B (tasks 7 and 8) starts with the
recordings. Identification, backup and measurement do not depend on part A and can
come first. Goldens do not depend on the plant values, because scenarios with a
plant have none. So the fit in part B changes no golden.

### D8: Measure before flashing

The first recordings use the firmware that is on the light. If the readout is 0113,
little is lost:

- voltage, current, cooling and the flux curve do not depend on the build;
- the D4v2's sources in release r2026-12-11 and in the lock differ only in hooks that are
  empty outside the host build. r2026-10-26 has the same D4v2 files, but slightly
  different shared settings and UI code;
- an older build can have another ramp table and regulation. Then the steps and the
  step-down times cannot be compared, only the currents and the cooling.

Flashing afterwards gives a light with a known build and factory settings. Turbo is
then repeated once for the comparison of the step-down times. If the light already
runs one of the two releases above, it need not be flashed at all.

### D9: Size and CI time

| Part | Lines |
|---|---|
| Both emulator programs, board line | 60 |
| simavr patches | 110 |
| Test programs | 120 |
| Plant: `top_ch` with tests, light model | 150 |
| Suite manifest, known issue, replays, patch | 130 |
| e2e tests | 280 |
| README, `plant/README.md`, hardware check page | 180 |
| **Part A** | **about 1,000** |
| Measured scenarios, test, fit, documentation | **about 350** |

Scenarios add about 350 lines and goldens 5,000 to 7,000 (D4K: 6,900). Actual, without
this change's own files: 1,370 lines added including about 280 of scenarios and 140 of
scenarios for the real light; goldens 4,228 (trial recording).

CI, estimated from the run of 2026-12-28 (D4K: suite 188 s, comparison 84 s) and the
local times, with an allowance for the replays: suite about 2.5 min and comparison about 1.5 min, both as
jobs of their own beside the longer ones. `test` (498 s) and `e2e-golden` (363 s)
grow by about 1 min each. Limit: 20 min for each. Stop and ask if `test` exceeds 11 min.

Measured on the branch, 2026-12-29: suite 194 s, comparison 99 s, `test` 586 s and
`e2e-golden` 506 s. Before the push the estimate was 180, 90, 525 and 450 s. `test` stays below
the 11 min above.

### D10: Stop and ask

- **[user OK]** before the goldens are recorded, before push and PR, before merge.
- **[user OK]** before the light is flashed; the user does it.
- A trace or golden of another light changes.
- The two emulators differ and the datasheet does not settle it.
- The light is not a 0113.
- The lock bits of the light prevent a backup.

## Decided on 2026-12-29

The light is a D4v2 with FET+1, expected to be a 0113. **That is not a readout**: part 1
of `docs/hardware-checks/d4v2.md` still comes before any flashing.

Go-ahead for part A, local work only, with the recommendations below: target 0113
only (no 0114, 0115, boost or D1), simavr is patched, the FET is a constant current
at first, the thermal scenario runs at 35 °C. The goldens, the push and the merge on
green CI were approved later that day. Flashing is not approved.

LED and cell of the light, added later that day: Luminus SST-20, 4500 K,
70 CRI, and a US18650VTC6. Four LEDs follows from the model.
Used in D5. Four was confirmed later. SST-20 fits a 0113 (it is no 219), but does not replace the readout.

Readout, later that day: version check 0113 with date 2026-12-11, red board with 4+2 pads.
The light already runs the release, so flashing is not needed (Q1, Q4).

## Questions for the user

| | Question | Recommendation |
|---|---|---|
| Q1 | Is the light a FET+1, or does it have another driver? | Read it out first (`docs/hardware-checks/d4v2.md`, part 1). It decides whether this change fits |
| Q2 | If it is not a 0113? | Do not flash. Finish part A only if a FET+1 is still of interest, else plan 0211 or the right target |
| Q3 | Build part A before the measurement? | Yes, if Q1 says 0113. It needs no light |
| Q4 | Which firmware to flash, if at all? | The release hex r2026-12-11 for the model number read out, after a backup. No own build |
| Q5 | FET as constant current or with a resistance? | Constant now. Resistance only if the measured light falls by more than 7 % where the bench holds it |
| Q6 | Patch simavr although it only serves the comparison? | Yes, about 110 lines. Without it the comparison is useless for this light |
| Q7 | Support 0114 and 0115 as well? | No, unless the light is one. It needs a fix in `build-fw.sh` for targets in subdirectories |

## Risks / Trade-offs

- [The light is no FET+1] → identification comes first; nothing else depends on it.
- [Fit to one light and one cell] → a second recording checks it and is not used for the fit.
- [Bins of the LEDs unknown] → the fit gives relative light and temperatures; absolute lumens stay estimates.
- [Turbo at about 17 A heats a 75 g light fast] → limits in `docs/hardware-checks/d4v2.md`.
- [simavr patch is wrong in a mode nobody uses] → it applies to mode 10 only; the D4K uses that mode too and must keep its traces.
