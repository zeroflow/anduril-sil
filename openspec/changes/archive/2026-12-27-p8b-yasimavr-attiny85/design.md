# Design

Marks: **[probed]** run while planning, in throwaway copies that are deleted
again; **[read]** read in source or datasheet, not run; **[assumed]** neither.
Datasheet: ATtiny25/45/85, Atmel 2586Q (08/2013); numbers in brackets are its
chapters.

## Context

See proposal.md for the motivation, and P8's design (D8, D9, D10) for where this
starts. Fork at the commit in `anduril.lock` (`3e80e02`), avr-gcc 14.3, simavr
`56ceb63` with our five patches, yasimavr with patches 0001 to 0025.

yasimavr was not run again for this plan. What is said about it is read in its
patched source, or comes from P8's probe, which booted the D4S there.

## Goals / Non-Goals

**Goals:** the D4S's unmodified image in both emulators; every timing rule that
its firmware touches checked against the datasheet; goldens that need no second
recording; numbers for the decision on simavr.

**Non-Goals:** a complete attiny85; physical accuracy of the D4S plant, for which
hardly any data exists.

## Decisions

### D1. Target `hank/emisar-d4s`

| Target | Chip | Flash of 8,192 | Static RAM of 512 | Remark |
|---|---|---|---|---|
| **`hank/emisar-d4s`** (0131) | attiny85 | 8,030 | 202 | 3x7135 and FET, one aux LED |
| `hank/emisar-d4s/219` (0132) | attiny85 | 8,030 | 202 | same code, FET limited to about 65 % |
| `hank/emisar-d4` | attiny85 | 8,116 | 192 | no aux LED |
| `hank/emisar-d4sv2` | **attiny1634** | - | - | another light |

[probed] It uses the most of the chip without needing timer 1, and leaves
162 bytes for test patches: the 16-bit canary fits (8,078), and so does the
thermal replay (8,030).

**Trap [probed]:** `./make hank/emisar-d4s` builds four lights, and
`avr-image.sh` takes the last, the V2 for the attiny1634. `./make
hw/<target>/anduril.h` matches exactly one. The build gets that form, and fails if
the result's chip is not the target's.

### D2. What the firmware uses

Read from the image's disassembly [probed]:

| Block | Use |
|---|---|
| Timer 0 | PWM output only: phase correct, no prescaler, OCR0A = 7135s (PB0), OCR0B = FET (PB1). No interrupt, TCNT0 never touched |
| Timer 1, PLL | not used |
| ADC | free running, clock / 128, left adjusted, interrupt. Battery: 1.1 V bandgap measured against VCC, no divider. Temperature: channel 15 against 1.1 V |
| Watchdog | interrupt every 16 ms awake, 128 ms in standby, changed with the WDCE sequence; a reset for `reboot()` |
| Sleep | idle, ADC noise reduction, power-down. Mode bits at MCUCR 4:3 |
| Pin change | PB3, the switch, **on the same port as the PWM outputs** |
| EEPROM | addresses 0 to 27, with 9-bit address registers; the chip has 512 bytes |
| Clock | CLKPR with the CLKPCE unlock, 8, 4 and 2 MHz |
| Vectors | PCINT0, ADC, WDT |

Programs in `backend/attiny85/test/` (group 4, all pass in both emulators): timer 0
`pwm`; ADC `adc`, `adcval`, `adcrate`; watchdog `wdt`, `wde`, `clkmany`, `reset`;
sleep `sleep`, `deadsleep`; pin change `wake`, `pwmpin`; EEPROM `eeprom`; clock
`clock`, `clkwdt`; instruction times and vectors `cycles`; everything without a
model `refuse`; end of a run `crash`. No program: the D4S's fuses, which both
backends set and the clock programs depend on.

Not used: DIDR0, OSCCAL, PRR, SPM, USI, comparator. Fuses from
`bin/flash-tiny85-fuses.sh`: 8 MHz, not divided.

### D3. Memory and state readout

**The readout needs no change to the image [probed].** `actual_level`, `voltage`,
`temperature`, `current_state` and all state functions are symbols in the ELF, as
on the D4K, and the emulator reads them from outside. Over 12 scenarios the stack
used 46 bytes at most, which leaves about 263 bytes that nothing ever wrote.

### D4. simavr: core exists, two corrections

simavr ships an attiny85 core with port, EEPROM, watchdog, ADC with bandgap and
temperature, both timers and USI. CLKPR is missing, as on the attiny1634; our
program models it. The probe changed about 55 lines of `main.c`.

Our five patches, removed one at a time over five D4S scenarios [probed]:

| Patch | Effect on the D4S |
|---|---|
| `adc-conversion-time` | needed, up to 6.3 ms |
| `eeprom-busy-time` | needed, 64 ms in `aux-config-7c` |
| `phase-correct-pwm`, `timer-tov-on-bottom-write`, `watchdog-without-wdce` | none |

Found by the probe, and to be corrected:

1. **Watchdog period on chips with WDCE.** simavr reads the old period after it
   has written the new one, sees no change, and leaves the running time-out as it
   is. The first tick after wake-up then comes after 128 ms instead of 16 ms, and
   short presses are lost. [8.4.1, table 8-3] A patch of 17 lines corrects it. With
   it all 12 D4K traces are byte-identical [probed].
2. **Button on a PWM port.** simavr's timer event writes the pin register back
   with an old button value, so the release is never seen. Our program must also
   set the external value of the pin. No patch to simavr.
3. **CLKPR unlock write (0x80)** must not count as prescaler 0 [6.5.2].

4. **WDCE and WDE in one write also set WDE and WDIE** [8.4.1.1, 8.5.2]; simavr sets
   only WDCE. The plan took this for a gap without effect. It is not: Anduril's
   `reboot()` writes 0xD8 once, and in simavr the chip never reset (2026-12-27,
   `reset.c`, `wde.c`). A patch of 3 lines corrects it. So simavr's library gets
   three patches for this chip: 1, 4 and the ADC rule of D6. Boot and click need
   only the first, so the stop condition of D9 does not apply.

5. **Free-running conversions fall behind the prescaler** [17.5]: 8 cycles in 1,000
   conversions in the D4S, because each starts up to an instruction late. Found by
   the comparison (group 6). A patch, `adc-running-prescaler`.
6. **The watchdog loses up to 3 cycles at each clock change** [8.4: its oscillator
   is its own], 2 us per tick in the firmware's delays. This is an error of our
   program, not of simavr. Found by the comparison.

5 and 6 hold for the attiny1634 as well. There they are left as they are, because
correcting them changes all 12 D4K traces and one golden (`battcheck-3c`)
[probed 2026-12-27]. The ADC rule of D6 changes none.

### D5. yasimavr: a description and two corrections

The library has WDCE handling, the left-adjust bit and compound EEPROM address
registers since P8 [read]. New:

- The chip description: 610 lines in P8's probe; the attiny1634's grew from
  its probe to 699.
- **CLKPR [read]:** the clock class takes 0x80 as prescaler 0 for the moment until
  the second write, and accepts a write without unlock [6.5.2].
- The ADC rule of D6.
- In `bus.cpp`: 512 bytes of EEPROM, and battery by VCC as for the X4.

### D6. ADC after a change of the reference

"Whenever these bits are changed, the next conversion will take 25 ADC clock
cycles" [17.13.1]. The firmware changes the reference each time it switches
between battery and temperature. simavr and yasimavr lengthen only the first
conversion after switching on [read].

With the rule added to simavr, all 12 D4S traces change, for the first time at
0.401 s, by up to 1.4 ms; every check still passes. One scenario
(`battcheck-3c`) also gets other values on `reg.clkpr` [probed].

**Decision:** correct it in both emulators, before any golden.

**The attiny1634 has the same rule** (checked 2026-12-27, Atmel-8303H, 19.13.1:
"when these bits are changed, the next conversion will take 25 ADC clock cycles").
**The D4K never triggers it [read]:** its firmware measures the battery on a
divider (ADMUX 0x86) and the temperature (0x8E), both against 1.1 V, so the
reference bits stay the same. The correction is therefore a setting per chip that
only the attiny85 has. The attiny1634's models stay as they are until the user
decides (reported as open).

**Open in the datasheet:** table 17-1 gives 13.5 clocks for auto-triggered
conversions, the text 13. Both emulators use 13, as in P8.

### D7. Plant with existing parts

No new plant code. `linear-pwm` takes the D4S as two channels, both feeding all
four LEDs: 7135s on `reg.ocr0a`, FET on `reg.ocr0b`. The light has no enable pins;
the direction bits in `reg.ddrb` serve as such [probed].

A FET connects the LEDs directly to the cell, so its current depends on cell
voltage and LED. The model treats it as a constant-current channel that is cut
when the voltage does not suffice. That is right at full duty and too high at
part duty on an empty cell. Alternative: a channel kind "direct", about
100 lines. Not proposed, because its input values have no source either.

| Value | Proposal | Source |
|---|---|---|
| 7135 current | 3 x 0.35 A | nominal; "FET+3" in the review on budgetlightforum.com/t/52204 |
| FET current | 14.5 A at full duty | **none**; chosen for 3,400 lm in the model against 3,000 to 5,000 claimed there. Correction of 2026-12-27: this is not what the model gives by itself. Without the limit it gives 23.4 A on a full cell, because the LED curve ends at 2.4 A per LED and is extended |
| LED | `nichia-519a` in place of XP-L HI or 219C | **none** for the exchange |
| Cell | `samsung-50s` in place of a 26650, both about 5 Ah | **none**; the light also takes 18650 (zeroair.org) |
| Thermal data | those of the D4K | **none**; no weight found |
| Drop of the protection diode | 0.20 V | the firmware's constant; its comment says 0.25 V. The real drop: **none** |

One measurement exists to look at: about 2,500 lm at the start and 1,956 lm after 30 s
with 219C LEDs (zeroair.org, 2019-02-01). It is a hint, not a limit in a test.

With this plant `asil check` passes [probed]: 49.0 °C peak and 46.1 °C at the end
of `plant-thermal`, and `plant-lvp` steps down from 112 to 6.

### D8. Suite: what carries over from the D4K

| | |
|---|---|
| **For free** | 8 golden scenarios and both plant scenarios; default checks; state names; process contract; comparison; thermal replay idea |
| **Changed** | `ramp-stepped` needs 3C instead of 6C, because the light has one channel mode. With 6C the ramp stays smooth and the test would show nothing |
| **Does not apply** | `aux-chatter`, `sleep-voltage` and their checks: they decode RGB, and this light has one aux LED on PB4. There is no known issue here |
| **New** | light model, manifest, replay patch (`MIN_THERM_STEPDOWN` 60 to 130). With it the head reaches 132.7 °C and breaks the limit clearly [probed] |

**Presses near ticks [probed].** After a wake-up by the button, ticks lie at the
press plus n x 16 ms. No press lies within 2 ms of one. The ticks at 8,328, 8,344
and 12,164 ms see a press and carry a ramp step 0.2 to 0.4 ms later. That is where
P8's late differences came from, so the scenarios are moved **before** the
goldens: at least 4 ms from a tick in both emulators, and no ramp step in the tick
that sees the press.

**Correction (2026-12-27).** The change after the ticks at 8,328, 8,344 and 12,164 ms
is no ramp step: it is the light going off because of that press, and without the
press it does not come. Moving the press cannot part them. In exchange, 49 other
button changes lay 3.97 ms from a tick, just below the 4 ms, and one off click in
`battcheck-3c` met a blink. All 50 were moved by 4 ms. Now every change is at least
4 ms from a tick in both emulators, and no level change that comes without the
press falls into the tick that sees it.

**No race in the watchdog sequence [probed].** An ADC interrupt between unlock and
write could leave the reset enabled. 1,000 switch-on times, 1,664 CPU offsets and
3,328 watchdog phases gave no reset: the sequence always starts just after an ADC
interrupt.

### D9. Size and stop limits

| Block | Lines |
|---|---|
| simavr: chip table, build, patches | 150 |
| yasimavr: description | 700 |
| yasimavr: corrections and bench code | 200 |
| Build, CLI, light model, manifest | 200 |
| Test programs (C) | 250 |
| Go tests | 400 |
| **Sum** | **1,900** |

**Counted on 2026-12-27**, added lines: simavr 319, yasimavr 839 (description 620,
corrections and bench code 219), build, CLI, light model and manifest 174, C
programs 478, Go tests 651; sum 2,461, 30 % above the plan. The limit for yasimavr
holds.

**Stop and ask** if any of this holds:

- simavr needs a third correction of its library for the D4S to boot and click;
- the yasimavr part exceeds 1,350 lines (1.5 times), or needs a block that D2 does
  not list;
- a D4K, D3AA or X4 trace changes.

### D10. simavr is the default, goldens only there

The suite takes 31 s in simavr [probed]. The D4K takes about twice as long there,
and in yasimavr again almost twice as long as in simavr (112 s against 61 s, P8).
One default for both classic chips is also simpler. The comparison covers yasimavr.

The price: if simavr goes later, the D4S goldens are recorded again, like the
D4K's.

### D11. CI

| Where | New | Cost |
|---|---|---|
| `sil` | D4S in simavr | about 1 min plus setup, own runner |
| `sil` | D4S in yasimavr | about 2 min plus setup, own runner [assumed] |
| `compare` | D4S | about 1 min plus setup, own runner [assumed] |
| `e2e-golden` | `TestD4SGoldens`, `TestD4SCompare` | about 1 min [assumed] |
| `test` | attiny85 programs in both emulators, process contract | **budget 90 s** |

The D4S suite in yasimavr is a matrix entry and not an e2e test, unlike the D4K's.
`test` is at 9 min, 13 with a cold cache, of 20. New yasimavr patches make the
cache cold once.

**Measured 2026-12-27** in the container: new tests in `test` 11 s warm, 71 s with
their firmware to build (budget 90 s); `TestD4SGoldens` 12 s, `TestD4SCompare` 24 s;
suites and comparison as in D12, S5.

**CI with a cold emulator cache** (run 52157897565): `test` 10:14 (P8: 12:47),
`e2e-golden` 6:30, D4S suite 1:55 in simavr and 3:19 in yasimavr (with the
emulator's build), D4S comparison 3:21.

**Stop and ask** if `test` exceeds 15 min cold or grows by more
than 90 s warm. The proposal is then to move the D4K suite in yasimavr to the
matrix as well, which frees over 3 min.

### D12. Criteria for the decision on simavr

Fixed now, filled in group 8, for D4K and D4S together. "Late" means: found by the
comparison after the emulator had passed all shared programs.

| | Criterion | Measured as | Speaks for keeping simavr if |
|---|---|---|---|
| S1 | Late errors in yasimavr | number in this change (P8: 1) | at least 1 |
| S2 | Late errors in simavr | number in this change | informs only |
| S3 | Errors in both | number that only the datasheet showed (now 1, D6) | informs only: a second emulator does not help there |
| S4 | Agreement | scenarios within the limits, share of the limit used | all, none listed |
| S5 | Time | suite in each emulator, CI minutes for the second one | yasimavr's `sil` entry for the D4S takes 5 min or more |
| S6 | Upkeep | patches and lines per emulator; new lines for this chip | simavr's part for the attiny85 is under 300 lines |

**Rule proposed.** It gives a recommendation; the user decides.

- S1 is at least 1: keep both.
- S1 is 0, S4 and S6 are met: simavr stays for the comparison. yasimavr becomes the
  default only if S5 allows it (under 5 min), else simavr stays the default.
- S1 is 0 and S6 is not met: propose to drop simavr, in a change of its own.
- S4 is not met: no recommendation until each difference has a cause.

**Filled on 2026-12-27.** "Container" is a clean ubuntu:26.04 with 4 CPUs.

| | Result | From |
|---|---|---|
| S1 | **0.** The comparison found no error in yasimavr that the programs had missed | group 6, `asil compare --target hank/emisar-d4s` |
| S2 | 2, both on simavr's side: the ADC falls behind its prescaler (simavr itself), the watchdog loses cycles at clock changes (our `main.c`). Both hold for the D4K as well | group 6, D4; `adcrate.c`, `clkmany.c` |
| S3 | 1: 25 ADC clocks after a change of the reference | datasheet 17.13.1, `adc.c` |
| S4 | met: D4S 10 of 10, D4K 12 of 12, none listed; below 1 % (D4S) and 13 % (D4K) of the tolerance used | `asil compare` of both targets |
| S5 | D4S suite 59 s in simavr, 101 s in yasimavr, comparison 20 s, each with its image build; yasimavr's own build 80 s without the cache. In CI, cold cache, yasimavr's `sil` entry takes 3:19, under the 5 min | container; CI run 52157897565 |
| S6 | 319 new lines in `backend/simavr` (81 removed), 142 of them in 4 patches: **not met**, the limit is 300. In all, simavr has 771 lines and 9 patches (277 lines), yasimavr 1,006 lines and 28 patches (5,662 lines) | `git diff --shortstat origin/main -- backend/simavr`, `wc -l` |

**What the rule says:** S1 is 0 and S6 is not met, so it proposes to drop simavr,
in a change of its own. It is close: S6 fails by 19 lines, and with 281 lines the
rule would keep simavr for the comparison. What the rule does not count:

- P8 found one late error in yasimavr, which had also moved an X4 golden. So it is
  one late yasimavr error in two chips.
- Dropping simavr moves the goldens of the D4K and the D4S to yasimavr. They must
  be recorded again, and both suites take about 1.7 times as long.
- The two drifts exist on simavr's side only. If simavr goes, the D4K needs no
  correction for them.

**Open, decided by nobody yet.** On 2026-12-27 the user kept both emulators for now.
The decision is a follow-up of its own (`Open Questions`) and does not hold this
change open. Nothing of simavr was removed.

## Decisions of the user

**Decided 2026-12-27.** The user approved the plan with all recommendations:

| Decision | Outcome |
|---|---|
| First light | `hank/emisar-d4s`, D1 |
| Default emulator of the D4S, and home of its goldens | simavr, D10 |
| ADC rule | corrected in both emulators before any golden, D6 |
| Plant | with estimates, each marked as one; no new code for the FET, D7 |
| Diode drop | 0.20 V, D7 |
| Checks for the single aux LED | not in this change, D8 |
| D4S suite in yasimavr | an entry of its own in the CI matrix, D11 |
| Rule for the later decision on simavr | D12 |

**Approved 2026-12-27, after the cross-check:** the eight goldens as reported; push,
PR and merge on green CI; the 25-clock rule and both drifts for the D4K later, as a
change of its own.

## Risks / Trade-offs

- **Both emulators can be wrong in the same way (D6).** → Every rule in D2 gets a
  program with the datasheet's value. The comparison is not evidence on its own.
- **The description in yasimavr grows beyond the estimate.** → Limit in D9; the
  D4S in simavr is complete and useful before that work starts.
- **A correction changes the D4K.** → Reference traces first; stop and ask.
- **Goldens are recorded too early.** → They come after both emulators agree and
  after the presses are moved, and only once.
- **Plant numbers look more certain than they are.** → Each is marked as an
  estimate; the checks need only the direction.
- **`test` runs into its limit.** → Budget and fallback in D11.
- **No real D4S.** What the datasheet leaves open stays open, and the README says so.

## Migration Plan

One branch and one PR to `claude/main`. Nothing existing changes, so a revert of
the merge removes the target. The simavr part (groups 1 and 2) stands on its own
if yasimavr stops at D9.

## Open Questions

- **Does simavr stay?** The numbers and the rule's proposal are in D12. It is best
  decided before the D4K's timing change, because two of its three corrections
  concern simavr only.
- 13 or 13.5 clocks per free-running conversion (D6): only a chip can tell. The
  difference is 8 us per conversion at 8 MHz.
