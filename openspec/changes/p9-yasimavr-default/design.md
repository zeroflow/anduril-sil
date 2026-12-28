# Design

Marks: **[probed]** run on 2026-12-27 on `cb5897d`; **[read]** from code or an
archived change; **[assumed]** not checked.

## Context

| Light | MCU | Host build | `avr` today | `avr` after part B | Comparison |
|---|---|---|---|---|---|
| D3AA | avr32dd20 | yes | yasimavr | yasimavr | host against yasimavr |
| X4 Stellar | attiny1616 | yes | yasimavr | yasimavr | host against yasimavr |
| D4K | attiny1634 | no | simavr | **yasimavr** | simavr against yasimavr |
| D4S | attiny85 | no | simavr | **yasimavr** | simavr against yasimavr |

[probed] = run for this plan on 2026-12-27, [read] = read in the code, [assumed] = not
checked.

## Goals / Non-Goals

**Goals:** the better emulator is the default, the other one stays as a second
opinion that notices errors, and every golden change has a cause.

**Non-Goals:** removing simavr; a faster yasimavr.

## Decisions

### D1. Both emulators stay

| | Errors that the comparison of the two emulators led to |
|---|---|
| P8 | simavr: watchdog period, TOV0 at a write of 0 to TCNT0, EEPROM time. yasimavr: timer order after a clock change, which had also moved an X4 golden |
| P8b | simavr: ADC drift, watchdog drift |
| this plan | simavr: interrupt enabled with its flag set. **yasimavr: timer queue (D2)** |

Two of them are errors in yasimavr's core, on chips that also have a host build, and
the comparison with the host build had not found them.

**Decided by the user, 2026-12-27 (task 4.1 of the first version of this plan):**
simavr is not removed. yasimavr is corrected (part A) and becomes the default of the
D4K and the D4S (part B).

### D2. The timer queue in yasimavr

**Error [probed]:** `CycleManager::process_timers()` marks a timer as "in its
callback" and never takes the mark off when the timer is scheduled again. From then
on `delay()` changes the timer's due time but leaves it at its old place in the queue.
It runs late if the timer ahead of it is due later. The core is shared by all chips.

**Correction:** clear the mark after the callback. One line, patch 0029:
`t->m_state &= ~STATE_PROCESSING;` between `t->next(...)` and the return to the queue.

| | Without 0029 | With 0029 |
|---|---|---|
| Program on the attiny1616: interrupt due about 12 us after a write | 3,901 us | 12 to 13 us |
| The same on the avr32dd20 | 3,250 us | 10 to 11 us |
| Program on the attiny1634, clocks to the interrupt | 21 to 172, depending on the phase | always 21 |
| X4 traces | - | 12 of 12 byte-identical |
| D4S traces | - | 10 of 10 byte-identical |
| D4K traces | - | 11 of 12 change, see D5 |
| **D3AA traces** | - | **9 of 12 change**: 1 us in eight scenarios, up to 1.8 ms in `aux-chatter` (no golden) |
| yasimavr's own tests | - | 158 pass |

All suites pass with it [probed]. The D3AA's goldens pass at their 5 ms tolerance, so
the files stay as they are. **Accepted by the user, 2026-12-27.**

Reading TIFR at the moment of an overflow could also lose the flag. With 0029 this no
longer happens (0 of 1,020 phases, 90 before) [probed], so it gets no patch.

### D3. What the comparison found, and which program covers it

"New" programs were written and run for this plan; each gives the wanted value with
the corrections, and where stated fails without them [probed].

| Error found | attiny1634 | attiny85 | attiny1616, avr32dd20 |
|---|---|---|---|
| Watchdog period | `wdt.c` | `wdt.c` | - |
| WDE set by the unlock write | `reset.c` | `wde.c`, `reset.c` | - |
| TOV0 at TCNT0 = 0 | `tcnt0.c` | not used by the light | - |
| EEPROM time | `eeprom.c` | `eeprom.c` | `eeprom.c`, `dd-eeprom.c` |
| ADC conversion time | `adc.c`, `adc1.c` | `adc.c` | `adc.c`, `dd-adc.c` |
| Phase-correct PWM | `pwm.c`, `pwm1.c` | `pwm.c` | - |
| Clock unlock | `clock.c` | `clock.c` | `dd-clock.c` |
| Button on a PWM port | light has none | `pwmpin.c` | - |
| 25 clocks after a reference change | **new `adcref.c`**: 13 everywhere without the rule | `adc.c` | - |
| ADC drift | **new `adcrate.c`** | `adcrate.c` | [assumed] not affected |
| Watchdog drift over clock changes | **new `clkmany.c`** | `clkmany.c` | - |
| Timer order after a clock change (0025, hit the X4) | `clkwdt.c`: 24 instead of 16 ms without 0025 | `clkwdt.c` | **gap; new `clktimer.c`**. attiny1616: an interrupt due after 6 ms comes after 15.6 ms without 0025. avr32dd20: passes with and without it, cause not looked for |
| Timer queue (0029) | **new `timerq.c`** | shares the core; the light has no such case | **new `timerq.c`** for both chips |
| Interrupt enabled with its flag set | **new `ovfflag.c`**: 30 clocks, simavr 342 | [assumed] the light does not do it | - |

Two versions of `clktimer.c` did not fail without 0025. It fails when TCB0 starts from
0 before each clock change, so that a faster clock brings it ahead of the periodic
interrupt. Until now, only one X4 golden and the host comparison guarded that error.

All programs run in both emulators where both know the chip. simavr fails `adcrate.c`,
`clkmany.c` and `ovfflag.c` on the attiny1634; until part B (D9) they are known gaps.

### D4. A comparison that notices such errors (part B)

The limits of 5 ms plus 1 % did not notice any of the four errors on the D4K, and
tighter ones would not help: a shift of 1 to 7 us can put a write behind a PWM
overflow instead of before it, which then costs up to 255 us, and that adds up. The
largest shift is the same with and without an error. The **median** of all shifts of a
scenario is not [probed]. D4K, in us, states of 400 us and more:

| simavr | yasimavr | Median, over the 12 scenarios | Scenarios above 100 us | Largest shift |
|---|---|---|---|---|
| corrected (D9) | corrected (0029) | **1 to 26** | **0** | 894 |
| corrected | without 0029 | 1 to 512 | 10 | 1,759 |
| without the pending interrupt | corrected | 45 to 670 | 9 | 4,495 |
| without the ADC correction | corrected | 85 to 636 | 11 | 1,888 |
| without the watchdog correction | corrected | 1 to 699 | 5 | 3,147 |
| as today | as today | 3 to 744 | 10 | 4,454 |

On the D4S the median is 1 to 2 us in all ten scenarios.

**Decision proposed:** between two emulators, `asil compare` also fails when the median
shift of a scenario is above **100 us**. That is 4 times the largest value without an
error and a fifth of what each error reaches in its worst scenario. The existing
limits stay. It needs D9 first: today ten scenarios of the D4K would fail.

It does not notice an error that concerns only a few changes of a scenario. For the
D4S that is the open 0.32 ms in `battcheck-3c` (D5). Those remain the programs' job.
For the D3AA and the X4 it does not apply: there the host build has no cycle times.

### D5. Goldens

D4K and D4S in yasimavr with 0029 and 0030, against today's golden files [probed].
"Largest shift" leaves out states shorter than 400 us.

| D4K | At 5 ms | Largest shift |
|---|---|---|
| `boot` | match | -0.65 ms |
| `on-off` | match | -1.17 ms |
| `ramp-hold` | match | -1.17 ms |
| `ramp-stepped` | match | -1.20 ms |
| `turbo-2c` | match | +0.77 ms |
| `aux-config-7c` | match | +0.68 ms |
| **`battcheck-3c`** | **mismatch** | +3.47 ms; some states of 100 to 400 us exist on one side only |
| **`lockout-4c`** | **mismatch** | +0.68 ms; one aux state of 0.3 ms at 11.009 s exists on one side only |

| D4S | At 5 ms | Largest shift |
|---|---|---|
| seven scenarios | match | 1 us |
| `battcheck-3c` | match | -0.32 ms |

**Causes for the D4K.** The two known drifts do not explain it. With both corrected in
simavr, up to 1.27 ms remained. Two more causes were found:

| Cause | Side that is wrong | Evidence |
|---|---|---|
| ADC drift, watchdog drift | simavr | P8b |
| Interrupt enabled with its flag set. The firmware does this each time the light goes on | simavr | `ovfflag.c`; `boot` then agrees to 1 us (was 45 us) and `lockout-4c` matches |
| Timer queue | yasimavr | D2; `lockout-4c` and `aux-config-7c` then agree to 3 us, `on-off` to 70 us (was 772 us) |

What remains against a simavr with its three corrections is at most 0.8 ms in the
golden scenarios. Two cases were followed to the end: the emulators are 1 to 7 us
apart, and a level is written just before a PWM overflow in one and just after it in
the other, which costs up to one PWM period of 255 us. `battcheck-3c` still differs in
short states.

**D4S, 0.32 ms: likely cause, not proven.** The first difference is 8 us, one ADC
clock, at the first conversion after a sleep (11.23 s). From there it wanders as ADC
interrupts fall before or after a clock change. Which side is right, only a chip can
tell.

**The 25-clock rule changes nothing** in any of the 46 traces of the four lights
[probed], because the D4K never changes the reference.

**Decision proposed:** record all 16 goldens once, after part A. Two D4K files must
change. If the others stay, they keep up to 1.2 of the 5 ms as an old offset.

### D6. Names and directories (part B)

`avr` and "no flag" mean yasimavr on the D4K and the D4S. `simavr` is the name of the
other one, built into `<target>@simavr/`. The manifests' `[yasimavr]` tables become
`[simavr]` with `goldens = false`. The golden files stay in `golden/`.

### D7. What the suite in simavr is still good for

| Use of simavr | CI |
|---|---|
| `asil compare` for the D4K and the D4S | one entry each: the reason to keep simavr |
| Test programs in both emulators | in `test`: they show which side is wrong |
| Whole suite with `--backend simavr` | **none; local only.** Its invariants and replays judge the same scenarios that `asil compare` already compares change by change. No error in D1 came from it [read]. Useful after a change to simavr's lock or patches |

### D8. Upstream drafts

They are the user's to post. Four simavr patches (`watchdog-wdce-period`,
`watchdog-wdce-write`, `adc-reference-change`, `adc-running-prescaler`), yasimavr's
0026 to 0028 and the two new errors had no draft. Part A writes them and deletes none.

### D9. Corrections in simavr (part B)

| Correction | Source | Size |
|---|---|---|
| Interrupt enabled with its flag set | datasheet 4.7: the flag is "remembered until the interrupt is enabled" (looked up in Atmel-8303H) | one patch, about 27 lines in `avr_timer.c` |
| ADC drift on the attiny1634 | 19.5: the prescaler "keeps running for as long as the ADEN bit is set" | one line; the attiny85 has it |
| Watchdog drift on the attiny1634 | 8.4: the watchdog has an oscillator of its own | one setting; the attiny85 has it |

The first one as it ran for D4 [probed]:

```diff
--- a/simavr/sim/avr_timer.c	2026-12-27 22:35:32.176605086 +0100
+++ b/simavr/sim/avr_timer.c	2026-12-27 22:35:39.465271796 +0100
@@ -911,6 +911,30 @@
 	.ioctl = avr_timer_ioctl,
 };
 
+/*
+ * An interrupt flag that was set while its enable bit was clear is remembered:
+ * the interrupt comes as soon as the bit is set.
+ */
+static void
+avr_timer_write_enable(
+		struct avr_t * avr,
+		avr_io_addr_t addr,
+		uint8_t v,
+		void * param)
+{
+	avr_timer_t * p = (avr_timer_t *)param;
+	avr_int_vector_t * vec[2 + AVR_TIMER_COMP_COUNT] = { &p->overflow, &p->icr };
+
+	for (int i = 0; i < AVR_TIMER_COMP_COUNT; i++)
+		vec[2 + i] = &p->comp[i].interrupt;
+	avr_core_watch_write(avr, addr, v);
+	for (int i = 0; i < 2 + AVR_TIMER_COMP_COUNT; i++)
+		if (vec[i]->vector && vec[i]->enable.reg == addr &&
+				avr_regbit_get(avr, vec[i]->enable) &&
+				avr_regbit_get(avr, vec[i]->raised))
+			avr_raise_interrupt(avr, vec[i]);
+}
+
 void
 avr_timer_init(
 		avr_t * avr,
@@ -966,6 +990,8 @@
 	// this assumes all the "pending" interrupt bits are in the same
 	// register. Might not be true on all devices ?
 	avr_register_io_write(avr, p->overflow.raised.reg, avr_timer_write_pending, p);
+	if (p->overflow.enable.reg)
+		avr_register_io_write(avr, p->overflow.enable.reg, avr_timer_write_enable, p);
 
 	/*
 	 * Even if the timer is 16 bits, we don't care to have watches on the
```

They change only simavr's traces. While simavr holds the goldens they would break
`battcheck-3c`, so they come together with the new goldens. The 25-clock rule
changes no trace, so simavr gets it in part A.

### D10. CI

Real runs, in seconds:

| Job | Warm | Cold | After part B, estimated |
|---|---|---|---|
| `test` | 598 to 724 | 614 | 420 to 540: `TestD4KSuiteYasimavr` alone takes over 180 |
| `e2e-golden` | 310 to 500 | 390 | the same |
| `sil` D4K | 130 to 140 (simavr) | 109 | 200 to 300 (yasimavr) |
| `sil` D4S in simavr | 83 to 146 | 115 | gone (D7) |
| `sil` D4S in yasimavr | 178 to 265 | 199 | the same, now with goldens |
| `compare` D4K, D4S | 73 to 189 | 143, 201 | the same |
| `compare` X4, D3AA | 53 to 158 | 145, 124 | the same |

Part A's own runs (PR #11) had no yasimavr cache, because the patches changed: `test` 810
to 908, `sil` D4S in yasimavr 156 to 288, `compare` D4K 153 to 205. Warm times with
part A are not measured yet. The D4S entry comes close to the limit when cold.

The D4K suite in yasimavr becomes the D4K's `sil` entry and leaves `test`. The limit is
5 minutes per target; above it: stop and ask.

## Decisions of the user

**Decided 2026-12-27**

| Decision | Outcome |
|---|---|
| Is simavr removed? | no (D1) |
| Part A | approved, with push and merge on green CI |
| D3AA traces move (D2) | accepted; golden files unchanged |

**Decided 2026-12-28, for part B** (task 4.1)

| | Decision | Outcome |
|---|---|---|
| 1 | Goldens (D5) | all 16 recorded once, after the user has seen the final table |
| 2 | Corrections in simavr (D9) | approved |
| 3 | Limit for the typical shift (D4) | approved: 100 us |
| 4 | D4S suite in simavr leaves CI (D7) | approved |

**Not yet approved:** the recording itself (6.2), push, PR and merge of part B (7.4).

## Risks / Trade-offs

- **Goldens could freeze a wrong timing.** → Each change has a cause in D5; open points
  are named there.
- **0029 changes the core for all chips.** → Part A repeats all suites and comparisons.
- **Both emulators can be wrong in the same way.** → Programs with datasheet values.

## Migration Plan

Part A as one PR. Then the user approves part B or not. Then part B as one PR. Each can
be undone by reverting its merge.

## Open Questions

TCNT0 = 0 in phase-correct mode, 13 or 13.5 ADC clocks, and the 8 us after a sleep on
the D4S: only a chip can tell.
