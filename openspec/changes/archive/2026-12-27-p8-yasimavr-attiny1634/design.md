# Design

Marks: **[probed]** ran in a throwaway build while planning, since deleted.
**[read]** taken from source code or a datasheet. **[assumed]** neither.

## Context

See proposal.md for the reason. Four chips, three models today:

| Light | Chip | Core | Backends today | After this change |
|---|---|---|---|---|
| D3AA | avr32dd20 | AVRxt | host, yasimavr | same |
| X4 Stellar | attiny1616 | AVRxt | host, yasimavr | same |
| D4K | attiny1634 | AVRe ("classic") | simavr | simavr, yasimavr |
| none yet | attiny85 | AVRe | none | own change, D10 |

yasimavr keeps the classic generation in a library of its own
(`lib_arch_avr`), written for the ATmega328 and the attiny84. The P7 patches
touched it only through the shared CPU core.

### The probe

A rough attiny1634 and attiny85 description, plus about 40 changed lines of
C++, on yasimavr `4b6c7c5` with our 13 patches:

- **The unmodified D4K image boots,** reads 3.70 V at 3.7 V, lights up on a click and
  sleeps in standby with a wake every 128 ms.
- Test program: 1664 clocks per ADC result at /128, 510 clocks per overflow on
  both timers, watchdog interrupt every 16 ms, all listed instruction counts right.
- **Three attiny85 images** (D4S, D4, BLF Q8) boot, turn on, ramp, switch the
  clock to 2 MHz and back, and sleep with a 128 ms wake.
- The D4K, while lit, runs about 50 times faster than real time.

Not probed: temperature, EEPROM contents, the bench's bus, thermal regulation,
the full suite, simavr's attiny85 core, and the effect of the SEI correction on X4
and D3AA traces.

### What is wrong in the older generation

| # | Block | Fault | Source |
|---|---|---|---|
| 1 | Interrupt controller | reads the boot vector bit, which tiny chips lack: the first interrupt ends the run | probed |
| 2 | ADC | a precedence error: 26 ADC clocks per conversion, not 13 | read |
| 3 | ADC | free running is never selected; the Python builder writes a field that the C++ code does not have | read |
| 4 | Clock | writes to CLKPR do nothing after reset | read |
| 5 | Watchdog | the interrupt switches itself off after one time-out; the chip does this only with WDE set | read, datasheet 8.5.2 |
| 6 | Watchdog | the period needs the WDCE bit, which the attiny1634 does not have | read |
| 7 | CPU core | entering an interrupt takes 0 clocks, not 4 | probed, datasheet 4.7.1 |
| 8 | CPU core | RCALL takes 4 clocks, not 3 | probed, instruction manual |
| 9 | CPU core | the rule "one instruction after SEI" is applied to CLI instead. **All chips are affected** | read; timing fits in the probe |
| 10 | Port | no pull-up register; a toggle through PINx stores the wrong old value | read |
| 11 | Timer | fixed 9 and 10 bit limits are ignored (the D4K does not use them) | read |
| 12 | attiny84 description | wrong GIMSK address, fuse order, ADC pins and prescalers, one vector twice | first two probed, others read |

**simavr has one error that P5 missed [probed, read]:** on a chip without WDCE
it drops the watchdog period. The D4K wakes every 16 ms in standby instead of
128 ms. The awake tick is not affected, because its period is 16 ms anyway.

## Goals / Non-Goals

**Goals:** the D4K's unmodified image in both emulators; every difference
explained by a source outside both; numbers for the decision about simavr.

**Non-Goals:** removing simavr; the attiny85; a host build for the attiny1634;
modes that the D4K does not use.

## Decisions

### D1. Split: this change is the attiny1634, the attiny85 follows

- The decision about simavr depends only on the chip that both emulators run.
- The core corrections (faults 1 to 9) are needed by both chips and get their check
  here, where a second emulator exists.
- The attiny85 adds a light, a plant and a suite. None of that helps the decision,
  and it would delay it.
- **Alternative, one change with the attiny85 as last groups:** saves one review
  round, but mixes results that change (D4K goldens) with a new target.

### D2. Work per block

P7 needed about 2,600 lines. The estimate here:

| Block | attiny84 part | Work | P8 lines | P7 lines |
|---|---|---|---|---|
| CPU core: entry, RCALL, SEI | shared | corrections 7, 8, 9 | 20 | 0 |
| Interrupt controller, sleep, reset | reuse | correction 1 | 10 | 0 |
| Clock | reuse | CLKPR write and unlock | 70 | 280 |
| Watchdog | reuse | corrections 5, 6 | 60 | 0 |
| ADC, reference, temperature | reuse | corrections 2, 3 | 60 | 800 |
| Ports | reuse | pull-up registers, correction 10 | 50 | 0 |
| Timers 0 and 1, pin change interrupts | reuse | description, correction 11 | 20 | 0 |
| EEPROM | reuse | description only | 0 | 360 |
| Chip description and builder | copy the structure, not the values | new; the probe's took 1,040 | 800 | 640 |
| Bindings, makefile | reuse | new fields | 20 | 200 |
| Bench: bus code for the classic library, dithered PWM channels, chip table, unlock check | - | new | 450 | 320 |
| Bench: backend names, `compare` for any two | - | Go | 250 | - |
| **Total** | | | **about 1,800** | **about 2,600** |

Tests come on top, about 250 lines of C and 400 of Go. The C++ models are mostly
there, so the lines sit in the description and the bench.

**Measured at the gate (task 2.5):** about 1,300 new lines without tests, below
the 1,700 of D9: patches 0014 to 0024 839, of them 699 the attiny1634
description; simavr's watchdog patch 10; bench 209; Go 242. Two faults were
not in the table: the pin change interrupt ignores its enable bit in GIMSK
(patch 0022), and yasimavr reads the fuses only at a reset, so the bench resets the
device after it has set them.

**At the end:** about 1,350 new lines without tests (estimate 1,800, stop at
2,700): patches 0014 to 0025 844, of them 699 the description; three simavr
patches about 25; bench 220; Go 260. Tests: 450 lines of C in the shared
programs, of which 9 existed before, and about 540 of Go.

The attiny84's YAML has too many errors to inherit from (fault 12). The
attiny1634 gets its own files, checked against the avr-libc register header.

### D3. Instruction timing of the classic core

Checked on an ATmega328 with yasimavr without our patches and with all 13:
**both give the same counts, so the patches did not break the older generation
[probed].** Patch 0006 acts only on chips marked as AVRxt [read]. Of PUSH, POP, ST,
STD, LD, LDD, STS, LDS, SBI, CBI, RCALL, CALL, ICALL, RET, RETI and LPM only
RCALL is wrong, and it was wrong before. Interrupt entry was missing before, too.

Faults 7 and 8 are corrected for the classic core only. Fault 9 is in code shared
by all chips and gets a patch of its own. If it changes an X4 or D3AA
trace, stop and ask: the correction is right by the manual, but the user decides about
other lights' results.

### D4. Both emulators behind one switch

- `--backend` also takes `simavr` and `yasimavr`. `avr` stays, as the target's
  default emulator. For the D4K that is simavr (decided in D8).
- `asil compare` hard-wires `host` and `avr` in messages, report fields and paths
  [read]. The comparison itself is symmetric. It gets two backend names;
  report fields are keyed by name, so the X4 and D3AA reports stay as they are.
- `bus.cpp` is fixed to yasimavr's newer library (memories, watchdog, unlock
  register, I/O addresses that start at 0x20) [read]. That part moves behind the
  chip table; the X4 and D3AA traces must stay byte-identical.
- Channel names of the D4K follow simavr's list. Its board data (switch, divider,
  dithered levels) moves to a file both backends read. The fork is not touched.

### D5. How the two emulators are compared

1. **Shared test programs first.** `backend/simavr/test/` and the P6 and P7
   programs become one set for the attiny1634, each with a datasheet value.
2. **Then the 12 suite scenarios** with `asil compare`. Both emulators run the same
   instructions, so the limits are tighter: 5 ms plus 1 % awake, `short_us` 200.
   The numbers are **[assumed]**; task 5.2 measures and the user confirms them.

| Difference | simavr | yasimavr | State |
|---|---|---|---|
| Phase-correct PWM overflow | twice too often | right | our patch |
| ADC time at /128 | too short | 26 clocks | our patch; correction 2 |
| CPU clock switching | not modelled | not after reset | `main.c` does it; correction 4 |
| Interrupt entry | 0 clocks | 0 clocks | `main.c` adds 4; correction 7 |
| **Watchdog period** | **ignored on this chip** | needs WDCE | **new patch**; correction 6 |
| Temperature sensor | exact code | linear by voltage | expected below 1 °C [assumed] |

**Which one is right?** Never by majority, and never by adjusting a number until
the traces match. In this order: reduce the difference to a small program; datasheet;
instruction manual; cycle count from the disassembly. If none settles it, the
entry says "only a real chip can". One such case is known: the attiny1634
datasheet gives 13 ADC clocks per conversion in the text of 19.5 and 14 for free
running in Table 19-1. Both emulators use 13 until someone measures it.

Both emulators follow the same datasheet, so agreement does not prove the
datasheet right. It does rule out most coding errors in the emulators.

**Decided by the user (2026-12-27)**

1. *A write of 0 to TCNT0 in phase-correct mode.* yasimavr's reading holds, and
   simavr gets a patch. The datasheet defines BOTTOM as "becomes 0x00" (Table
   11-1) and sets TOV0 "each time the counter reaches BOTTOM" (11.7.4). It does
   not mention CPU writes here, as it does for the compare match (11.5.2), and
   nothing more explicit was found. **Not confirmed on a real chip.** With the
   patch, `tcnt0.c` gives the same times in both: TOV0 seen after 16 clocks,
   counting up or down, and the next one 506 later; before, simavr took 524.
   The level check of the D4K gets 300 us: 247 us measured plus 53 us.
2. *Presses on a tick* move between two ticks.
3. *The lost 107 us level pulse* in `battcheck-3c` is accepted.

**Moved edges.** 43 button edges in 10 scenarios lay within 0.4 ms of a 16 ms
tick in at least one emulator, all others at least 2 ms away. Each moved by
+8 ms, so a click gets 8 ms longer or its pause does; no click count changes.

| Edges, old -> new (ms) | Scenarios |
|---|---|
| 8240 -> 8248 | all ten but `ramp-hold`, `aux-chatter` (there 3240 -> 3248) |
| 8720 -> 8728, 8960 -> 8968 | `aux-config-7c`, `battcheck-3c`, `ramp-stepped`, `turbo-2c`, `plant-lvp`, `plant-thermal` |
| 9440 -> 9448 | the same without `aux-config-7c` |
| 12060 -> 12068 | `battcheck-3c`, `plant-thermal` |
| 13240 -> 13248 | `lockout-4c`, `turbo-2c`, `plant-lvp` |
| 15000 -> 15008, 15240 -> 15248 | `turbo-2c`, `plant-lvp` |
| 14560 -> 14568 | `ramp-hold` |
| 12940, 13420, 13660, 23900, each + 8 | `ramp-stepped` |
| 13740 -> 13748 | `plant-thermal` |
| 20300 -> 20308 | `battcheck-3c` |
| 75000 -> 75008 | `plant-lvp` |

**The cross-check, closed.** With points 1 and 2 done, 9 of 12 scenarios still
differed. Four more causes, removed one after the other:

| Added | Scenarios that differ |
|---|---|
| points 1 and 2 | 9 |
| A. third press 16 ms earlier | 3: `ramp-stepped`, `battcheck-3c`, `aux-config-7c` |
| B. simavr keeps EEPE set for 3.4 ms | 3, `aux-config-7c` 15 ms apart instead of 264 |
| C. yasimavr sorts its timer queue after a clock change | 2: `ramp-stepped`, `battcheck-3c` |
| D. `short_us` 400 instead of 200 | 0 |

A, B, the stop on SPMCSR and the external timer clocks, and the start of C and D
were decided by the coordinator (2026-12-27) while the user was away. The user
has since approved C and D and did not object to the others.

- **A. A ramp step on the tick that sees the press.** The third press, 8.360 s,
  is not on a tick but midway between two, so point 2 does not cover it. The
  tick at 8.368 s sees it, and a step of the smooth ramp falls on that tick:
  0.1 ms before it in simavr (level 65), 1 ms after it in yasimavr (64). The
  step times drift by up to 0.9 ms in 300 ms because an interrupt costs a
  quarter of the time when it falls into the short stretch at full clock.
  Interrupt and instruction counts are the same. `battcheck-3c` has the same at
  12.180 s, `aux-chatter` at 3.360 s. With the press at 8.344 s, both emulators
  reach level 63 in 100 of 100 runs with a stall of 0 to 990 cycles and in 33
  of 33 start times; at 8.360 s simavr gives 65 in 13 and 64 in 87 stall runs.
- **B. simavr clears EEPE at once** (datasheet 5.3.1, Table 5-1: 3.4 ms).
  Saving the settings after 7C writes 79 bytes: 0.4 ms in simavr, 265 ms in
  yasimavr. `eeprom.c` lists it as a known gap.
- **C. yasimavr's timer queue is out of order after a clock change.**
  `CycleManager::update_clocks()` gives the timers of other clock domains new
  times but leaves the queue as it was, and only the front is looked at. After
  the save, the watchdog tick due at 9.728 s comes at 9.767 s, and two more are
  lost. This is the core library and none of the faults 7 to 9 (**stop rule of
  D9**). The trial also changes the X4: three traces (`aux-config-7c`,
  `lockout-4c`, `ramp-stepped`) and one golden, which moves by 31 ms after its
  settings are saved. All D3AA traces stay as they are. yasimavr's own tests
  and our test programs did not show this fault: it counts for K7.
- **D. The filter for short states cuts through a group of real ones.** After a
  level change the firmware waits for an overflow of timer 0, up to 255 us, plus
  interrupts. Such states last 60 to about 400 us in both emulators, and where
  one lasts 199 us in one and 201 in the other, only one is left out.

**`plant-lvp`** then used 91 % of its tolerance, by a shift of 10 ms at 8.557 s.
The cause is A once more: only in this scenario the UI state changes during the
fade (8.514 s), and from there the fade steps every 10 ms instead of 5.4. One
step lies next to that moment, 1.4 ms before it in simavr and 0.2 ms after it in
yasimavr, so one emulator is a step ahead for the slow part. Its third press moved by another 16 ms (8.344 -> 8.328 s), and it uses 9 %.

**The new X4 timing after C is right**, shown twice without the D4K: the periodic
interrupts after the settings save lie on the grid of 15.625 ms (DS40001997,
chapter 23) again, where one gap had been 62.7 ms with ticks lost; and the X4's
comparison with its host build improves for the scenarios concerned
(`aux-config-7c` 48 % -> 8 %, `lockout-4c` 38 % -> 37 %, `ramp-stepped` stays at 60 %).
One X4 golden was recorded again for it, `golden-avr/aux-config-7c` (10.110 ->
10.079 s after the save).

**Moved for A:** 8360 -> 8344 in every scenario that has this press (`plant-lvp`:
8328), 12180 -> 12164 in `battcheck-3c`, 3360 -> 3344 in `aux-chatter`.

**Proof that the comparison finds errors (5.5).** One correction taken out at a
time, at the final settings:

| Taken out | Result | First difference |
|---|---|---|
| simavr: watchdog period | fails, 11 of 12 scenarios | 0.418 s, +111 ms |
| simavr: ADC conversion time | fails, 12 of 12 | 0.050 s, -20 ms |
| simavr: EEPROM busy time | fails, `aux-config-7c` | 9.451 s, +264 ms |
| yasimavr: interrupt entry 0 instead of 4 cycles | fails, 11 of 12 | 8.367 s, -14 ms |
| firmware on one side: 16-bit canary (`TestD4KCompare`) | fails, `ramp-stepped` | 1 s apart |
| **simavr: TOV0 at a write of 0 to TCNT0** | **passes**, 28 % used instead of 13 % | - |

**The gap at 400 us.** The comparison does not see the missing TCNT0 patch. A level
change comes only about 0.25 ms later without it, far below 5 ms, and the short
states that it lengthens are left out. At 200 us it would fail, but there it
fails with all patches in as well, because of D. The user accepts the gap, since
a test program covers it: **`TestAVRTCNT0Write`** (`tcnt0.c`) fails for simavr
without the patch, with TOV0 524 clocks after the write instead of 16, counting
up and down, and passes with it (checked both ways, 2026-12-27).

### D6. Correcting simavr's watchdog changes D4K goldens

The new patch lets a chip without WDCE take the period bits. Expected: every
D4K scenario with sleep changes in aux timing and sleep voltage. The user
approves a table of old and new times before anything is recorded. This is
worth doing even if simavr is dropped later, because the goldens stay.

**What changed in the eight goldens, and why.** The causes were added one at a
time, from the goldens of `377e956`: simavr's watchdog patch, its TCNT0 patch, the
presses moved by 8 ms (scenarios of `818fbb3`), the third press (scenarios of
`b76d62c`), its EEPROM patch. Without the three patches and with the old
scenarios, the run gives the old goldens byte for byte, and the last stage gives the
recorded ones byte for byte, so no other cause is left. Times in s; "longest
shift" leaves out the aux LEDs in the first stage and single short states.

| Golden | Watchdog: writes to `reg.puea` | TCNT0: longest shift | Presses +8 ms: longest shift | Third press | EEPROM |
|---|---|---|---|---|---|
| `boot` | 44 -> 8, first 0.418 -> 0.530 | -0.1 ms | - | - | - |
| `on-off` | 50 -> 9, 0.418 -> 0.530 | +0.9 ms | - | - | - |
| `ramp-hold` | 50 -> 11, 0.418 -> 0.530 | +1.3 ms | +16.3 ms, off 14.849 -> 14.865 | - | - |
| `ramp-stepped` | 64 -> 21, 0.418 -> 0.530 | +2.4 ms | +0.1 ms | top level 65 -> 63 at 8.355 | +3.4 ms from 11.360 on |
| `turbo-2c` | 62 -> 14, 0.418 -> 0.530 | +16.4 ms from 15.529 to 15.662: one tick, the press at 15.000 lay on one | on 13.529 -> 13.545 | 65 -> 63 at 8.355 | below 0.1 ms |
| `battcheck-3c` | 136 -> 92, 0.418 -> 0.530 | +0.9 ms, readout +1 to +4 ms | below 1 ms | 65 -> 63, twice (8.355, 12.18); readout 13.551 -> 13.524 | below 0.2 ms |
| `lockout-4c` | 78 -> 21, 0.418 -> 0.530 | +1.9 ms | +0.1 ms | 65 -> 63 at 8.355 | - |
| `aux-config-7c` | 58 -> 14, 0.418 -> 0.530 | +1.3 ms | +0.1 ms | 65 -> 63 at 8.355 | 9.451 -> 9.716, +265 ms (79 bytes saved) |

- **Watchdog.** In standby the light wakes every 128 ms instead of 16, so the aux
  LEDs change 8 times more slowly. Nothing else moves by more than 2 ms. In
  `battcheck-3c` the accepted 107 us level pulse at 20.606 s is gone.
- **Third press.** The fade stops at level 63 instead of 65, so levels 64, 65, 64
  and 63 are not passed through, and the fade-out ends 45 ms earlier.
- **Presses.** The button events themselves move by 8 ms.
- **`battcheck-3c`** also gains and loses states of 0.1 to 0.6 ms in three of the
  stages, at the edges of the blinks and at the start of battery check, where
  `channel_mode_state` now lasts long enough to be recorded. States that last
  0.6 ms or longer keep their values and order in every stage, apart from the
  levels named above, and the readout blinks 3, 6 and 4 times as before
  (the press at 20.240 s ends it).

### D7. 3C from off in the Simple UI

**First result [probed], same image, both emulators, 3.7 V:**

| Press / period | yasimavr, 16 start times | simavr, 4 start times |
|---|---|---|
| 60 / 120 ms | 15 of 16 abort | 4 of 4 abort |
| 50 / 100 ms | none | none |
| 100 / 200 ms | none | none |
| 130 / 260 ms | none | none |

Single runs in yasimavr with other timings: 40/90, 60/150 and 80/160 ms abort,
100/250 ms does not.

In yasimavr, every abort of the table happened while the fade-out was still running when
battery check began, and never without it. That is the mechanism P5
described. The P5 note says "at all 8 click speeds tried"; with these speeds that is not
so, and task 6.1 clears it up.

**Result (6.1, 6.2), 8 timings with 16 start times each, both emulators:**

| Press / period | Aborts, simavr and yasimavr | Fade-out when battery check begins |
|---|---|---|
| 40/90, 60/120, 60/150, 80/160 ms | 16 of 16 each | still running |
| 50/100, 100/200, 100/250, 130/260 ms | none | over |

The emulators agree in all 128 pairs. An abort comes 28 ms (simavr) or 31 ms
(yasimavr) after battery check begins. With P5's correction in the firmware (a
patched copy, not the fork) no run aborts. Written up in
`docs/spikes/avr-emulator.md`; the upstream draft is in `docs/upstream/README.md`.

Two independently written emulators agree, so an emulator error is an unlikely
cause. It points to a **race in the firmware that depends on the click
rhythm**. yasimavr can settle that much. It cannot say how often a real light does it:
both emulators assume an exact 8 MHz oscillator. The last word is a real
attiny1634 light. The finding is documented and drafted, not posted.

### D8. Criteria for the decision about simavr

Group 7 fills this table. **The user decides, not the result.**

Filled on 2026-12-27. "Container" is a clean ubuntu:26.04 with 4 CPUs (task 8.2).

| # | Criterion | simavr can go if | Result | Met | From |
|---|---|---|---|---|---|
| K1 | D4K scenarios agree | 12 of 12, no listed difference caused by yasimavr | 12 of 12, none listed, at most 13 % of the tolerance used | yes, at `short_us` 400 | `asil compare --target hank/emisar-d4k-3ch` |
| K2 | Datasheet values | yasimavr passes all shared programs | all pass; simavr has four known gaps, none that the D4K depends on | yes | `go test ./e2e -run TestAVR` |
| K3 | Causes | every difference has a cause and a source | every one, listed in D5; the meaning of a write of 0 to TCNT0 rests on the datasheet's wording only | yes, with that reservation | D5, `TestAVRTCNT0Write` |
| K4 | Suite in yasimavr | invariants, replays, known issue and canary as in simavr | 40 passed, 1 known, 0 failed (simavr 48: its 8 goldens on top) | yes | `asil check --backend yasimavr`, `TestD4KSuiteYasimavr` |
| K5 | Process contract | all D4K tests pass | all pass | yes | `go test ./e2e -run TestD4K` |
| K6 | Time in CI | the D4K entry is not slower than with simavr | suite 112 s against 61 s; emulator and image build 77 s against 7 s (cached in CI) | **no** | container |
| K7 | Late errors in yasimavr | the comparison found none that the test programs had missed | it found the timer queue out of order after a clock change (0025). It had also delayed an X4 golden by 31 ms, unnoticed since P6 | **no** | D5, C |

K7 is the one that speaks for a second opinion: if the comparison still finds a
yasimavr error after its own tests passed, the comparison has earned its place.

**What dropping would cost and save:**

| | Effect |
|---|---|
| CI time | saves the comparison (22 s in the container), but the suite gets 51 s slower |
| Code | about 675 lines in `backend/simavr`, five patches (135 lines of patch files), one lock |
| PR #148 | open as of 2026-12-27. Our five simavr findings stay as drafts, but we could no longer check them against new simavr versions |
| Second opinion | lost for the attiny1634. It found three errors in simavr (watchdog period, TCNT0, EEPROM time) and one in yasimavr that also concerned the X4 |
| Risk of one maintainer | yasimavr is pinned by commit and we carry our patches, so a stop upstream does not stop us; new chips would be ours alone |

**Three outcomes:** (a) keep both as they are; (b) yasimavr becomes the D4K's
default and simavr stays only for the comparison; (c) remove simavr.

**Recommendation: (a), and ask again after the attiny85 change.** Before the
measurements the leaning was (b), if K1 to K6 held. K6 does not: as the default, yasimavr
costs 51 s per run and gives the same verdicts. K7 speaks against (c). The
comparison costs 22 s.

**Decided by the user, 2026-12-27: (a).** Both emulators stay, and `avr` means
simavr for the D4K. The question comes up again after the attiny85 change. Task 7.3
does not apply, and nothing of simavr was removed. A removal would be a change of
its own.

### D9. Feasibility gate

Group 2 builds the smallest set that boots in the bench. It passes if the
unmodified image ticks every 16 ms awake and 128 ms in standby, blinks at boot,
and turns on with a click. **Stop and ask** if any of this holds:

- more than 1,700 new lines at the gate, or more than 2,700 expected (1.5
  times the estimate);
- the core library needs a change other than faults 7, 8 and 9;
- the firmware needs a block that D2 does not list;
- an X4 or D3AA trace changes.

### D10. Prepared for the attiny85 change

**Missing in yasimavr:** the description (the probe's took 610 lines), 9-bit
EEPROM addresses, ADC channels and the left-adjust bit in ADMUX. The watchdog
with WDCE and the clock unlock with CLKPCE fit the existing classes. Timer 1
of this chip (8 bit, own registers, PLL) has no model, and only lights with PWM
on PB4 need it: about 450 lines more. Without it about 900 lines, with suite and
bench table.

**All 17 attiny85 images we tried build** with our toolchain, 8,020 to 8,174 of
8,192 bytes [probed].

| Candidate | Exercises | 16-bit canary fits | Remark |
|---|---|---|---|
| **`hank/emisar-d4s`** | 7135 and FET, battery by VCC, temperature, clock switching, aux LED | yes | **recommended**, booted in the probe |
| `hank/emisar-d4` | the same without aux LED | yes | simplest, booted in the probe |
| `sofirn/blf-q8` | the same as the D4 | no | booted in the probe |
| `lumintop/blf-gt` | voltage divider | no | |
| `sofirn/blf-lt1` | dithered PWM, two colours | no | no clock switching, no temperature |
| `lumintop/fw3a`, `hank/emisar-d18` | three channels | yes | needs the timer 1 model |

**No host build.** It would need a third register model in the fork. The emulator
is fast enough, and a host build cannot show 16-bit errors.

**A trap to fix there:** `./make NAME` builds every light whose name contains
NAME, and `backend/avr-image.sh` takes the last image. For `hank/emisar-d4`
that is another light, even one with another chip [probed]. The D4K is not affected.

### D11. CI

One more entry in the `compare` matrix. The `sil` matrix keeps its five entries;
the D4K suite in yasimavr runs as an e2e test, so no job doubles before the
decision. New e2e tests follow the naming rule of the split jobs: names that end
in `Goldens` or `Compare` run in `e2e-golden`, all others in `test`. The cached
yasimavr build serves all chips.

That test runs the whole suite in one `asil check` call. It takes about 110 s
locally and was still running after 3 minutes on GitHub's runner, where the
helper's limit for every call ended it (run 52105319058). This one call may take 10
minutes; the limit of the other calls and all assertions are unchanged.

### D12. Upstream drafts

Patches from 0014 on, each building and passing yasimavr's own tests: SEI,
classic core timing, interrupt controller, watchdog, ADC, clock, ports, builder
fields, attiny84 description, attiny1634. yasimavr's test
`test_avr_watchdog_interrupt` expects fault 5 [read] and is changed with it. The
ATmega328 datasheet must be checked first, since the test runs on that chip. The
simavr watchdog patch gets a draft beside the two existing ones.

**At the end:** 0014 to 0025, twelve patches: also the pin change enable bit
(0022) and the timer queue after a clock change (0025). The ATmega328P datasheet
says the same about WDIE as the ATtiny1634's (11.9.2: it is cleared only with
WDE set), so the test was wrong. simavr gets three drafts more: watchdog, EEPROM
time and TCNT0.

Each step from 0014 to 0025 was built and yasimavr's 158 tests run on it: all
pass, apart from one failure of `test_cli_gdb` after 0016. Repeated 60 times each
with 0001 to 0013, up to 0016 and up to 0025, that test's shutdown took 6 to 7 s
instead of 0.1 s in 4 to 6 of each 60 runs, in all three alike; the test gives up
at 10 s, and in a first round after 0016 it did so in 4 of 40 runs. It comes from
a part of yasimavr that the bench does not use, noted in the drafts.

## Open decisions for the user

The plan follows the defaults. A different answer changes the tasks named.

| Decision | Default | Changes |
|---|---|---|
| Attiny85 in its own change | yes, D1 | adds groups here |
| Correct simavr's watchdog and record the D4K goldens again | yes, D6 | 5.4, 5.5 |
| Correct the SEI rule for all chips | yes, if X4 and D3AA traces stay the same; else ask | 2.2 |
| Meaning of `avr` for the D4K during this change | simavr | 1.3 |
| Limits between two emulators | 5 ms plus 1 % awake | 5.2 |
| Does a failed D4K comparison fail CI | yes | 8.1 |
| First attiny85 light | `hank/emisar-d4s` | next change |
| Keep, demote or drop simavr | decided 2026-12-27: keep both, simavr is the default (D8) | 7.2, 7.3 |

## Risks / Trade-offs

- **Both emulators share a wrong reading of the datasheet** → D5 names open
  points; only a real D4K settles them.
- **More faults in the classic library than the probe found** → test programs before
  the suite, limits in D9.
- **The SEI correction changes X4 or D3AA traces** → own patch, byte comparison, stop.
- **Drift in long scenarios exceeds the tighter limits** → find the cause first;
  a wider limit is the user's decision.
- **The bench change breaks the newer chips** → byte-identical traces in tasks 1.2 and 1.4.
- **The workflow changed on `claude/main` after this plan's base** → rebase before
  group 1.

## Migration Plan

Groups 1 to 4 add a backend and change no result. Group 5 changes D4K goldens.
Going back means removing the new simavr patch and resetting those goldens.
Removing the CI entry and the manifest's compare section disables the
comparison.

## Open Questions

- Does 3C from off end early on a real attiny1634 light with quick 60 ms presses?
- Does a free-running conversion take 13 or 14 ADC clocks on a real attiny1634?
