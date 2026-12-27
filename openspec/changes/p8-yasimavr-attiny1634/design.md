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
  default emulator. For the D4K that is simavr until the user decides.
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

**State of the cross-check: open, three points for the user**

1. *A write of 0 to TCNT0 in phase-correct mode* (`set_hw_levels()` does it at
   each level change). yasimavr raises the overflow with the next timer clock,
   simavr one full period (510 clocks) later. The datasheet defines BOTTOM as
   "becomes 0x00" (Table 11-1) and sets TOV0 "each time the counter reaches
   BOTTOM" (11.7.4), which favours yasimavr. It does not mention CPU writes
   here, as it does for the compare match (11.5.2). In yasimavr the interrupt also delays
   the store of `actual_level` by up to 247 us, more than the settle time of
   200 us: `level_zero` fails in `battcheck-3c`.
2. *A press that falls on a tick.* With simavr's watchdog corrected, 10 of 12
   scenarios still differ. All times before the third press agree within
   1.4 ms, but the tick at 8.368 s sees the ramp at level 65 in simavr and 64 in
   yasimavr. One stall of 0 to 990 cycles at 8.066 s moves simavr to 64 in 76 of
   100 runs, so neither value is an error. Raising the overflow in simavr as in
   point 1 leaves 9 of 12 different.
3. *simavr's goldens with the watchdog corrected.* States keep their order.
   Levels do in 7 of 8 goldens; in `battcheck-3c` one 107 us level pulse at
   20.606 s is no longer recorded. The unfiltered traces both have it.

### D6. Correcting simavr's watchdog changes D4K goldens

The new patch lets a chip without WDCE take the period bits. Expected: every
D4K scenario with sleep changes in aux timing and sleep voltage. The user
approves a table of old and new times before anything is recorded. This is
worth doing even if simavr is dropped later, because the goldens stay.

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

Two independently written emulators agree, so an emulator error is an unlikely
cause. It points to a **race in the firmware that depends on the click
rhythm**. yasimavr can settle that much. It cannot say how often a real light does it:
both emulators assume an exact 8 MHz oscillator. The last word is a real
attiny1634 light. The finding is documented and drafted, not posted.

### D8. Criteria for the decision about simavr

Group 7 fills this table. **The user decides, not the result.**

| # | Criterion | Checked by | simavr can go if |
|---|---|---|---|
| K1 | D4K scenarios agree | `asil compare` | 12 of 12, no listed difference caused by yasimavr |
| K2 | Datasheet values | shared test programs | yasimavr passes all |
| K3 | Causes | list from 5.3 | every difference has a cause and a source |
| K4 | Suite in yasimavr | `asil check` | invariants, both replays, known issue and 16-bit canary as in simavr |
| K5 | Process contract | e2e tests | all D4K tests pass, instance and EEPROM included |
| K6 | Time in CI | run page | the D4K entry is not slower than with simavr |
| K7 | Late errors in yasimavr | list from 5.3 | the comparison found none that the test programs had missed |

K7 is the one that speaks for a second opinion: if the comparison still finds a
yasimavr error after its own tests passed, the comparison has earned its place.

**What dropping would cost and save:**

| | Effect |
|---|---|
| CI time | saves the slowest suite entry: 2 min 21 s with simavr, against 53 and 66 s for the two yasimavr entries (run of 2026-12-26). The comparison entry goes too |
| Code | about 690 lines in `backend/simavr` without its test programs, three patches, one lock file |
| PR #148 | open as of 2026-12-27. Our three simavr findings stay as drafts, but we could no longer check them against new simavr versions |
| Second opinion | lost for the attiny1634. This plan alone found one simavr error with it |
| Risk of one maintainer | yasimavr is pinned by commit and we carry our patches, so a stop upstream does not stop us; new chips would be ours alone |

**Three outcomes:** (a) keep both as they are; (b) yasimavr becomes the D4K's
default and simavr stays only for the comparison; (c) remove simavr. Leaning:
**(b)** if K1 to K6 hold, and (c) after the attiny85 change. The removal is a
change of its own in any case.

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

### D12. Upstream drafts

Patches from 0014 on, each building and passing yasimavr's own tests: SEI,
classic core timing, interrupt controller, watchdog, ADC, clock, ports, builder
fields, attiny84 description, attiny1634. yasimavr's test
`test_avr_watchdog_interrupt` expects fault 5 [read] and is changed with it. The
ATmega328 datasheet must be checked first, since the test runs on that chip. The
simavr watchdog patch gets a draft beside the two existing ones.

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
| Keep, demote or drop simavr | after group 7 | 7.2 |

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
