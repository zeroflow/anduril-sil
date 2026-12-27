# Design

Marks: **[probed]** run on 2026-12-27 on `cb5897d`; **[read]** from code or an
archived change; **[assumed]** not checked.

## Context

| Light | MCU | Host build | AVR image today | Comparison today | After part B |
|---|---|---|---|---|---|
| D3AA | avr32dd20 | yes | yasimavr | host against yasimavr | unchanged |
| X4 Stellar | attiny1616 | yes | yasimavr | host against yasimavr | unchanged |
| D4K | attiny1634 | **no** | simavr (default), yasimavr | the two emulators | **none** |
| D4S | attiny85 | **no** | simavr (default), yasimavr | the two emulators | **none** |

P8 decided against a host build for the attiny1634 (its D10), P8b for the attiny85.

## Goals / Non-Goals

**Goals:** one AVR emulator, no knowledge lost, every golden change with a cause.

**Non-Goals:** a new second opinion; a faster yasimavr.

## Decisions

### D1. Two parts, and a second look at the decision between them

Part A (groups 1 to 3) improves yasimavr while simavr can still check it. Part B
(groups 5 to 8) removes simavr. Between them the user confirms the removal or stops
there (group 4).

| | Errors the comparison of two emulators found |
|---|---|
| P8 | simavr: watchdog period, TOV0 at a write of 0 to TCNT0, EEPROM time. yasimavr: timer order after a clock change, which had also moved an X4 golden |
| P8b | simavr side: ADC drift, watchdog drift |
| this plan | simavr: interrupt enabled with its flag set. **yasimavr: timer queue (D2)** |

That makes two late errors in yasimavr's core, both on chips that also have a host
build, and in both cases the host comparison did not find them. P8b's rule says
"keep both" from one on. What the rule does not count: `asil compare` itself passed
each time in this plan. The new errors came from tracing differences that are inside
its limits, which nobody does in daily use.

**Recommendation:** part A in any case. For part B the evidence leans to keeping
simavr for the comparison alone, with yasimavr as the default (alternative B2 below).
Removal is defensible if simplicity counts more: the known errors are then covered by
programs, the unknown ones are not.

| Option at group 4 | Effect |
|---|---|
| B1: remove (decided 2026-12-27) | groups 5 to 8 |
| B2: yasimavr is the default and holds the goldens, simavr stays for `asil compare` | groups 5 and 7.1 only, the plan is revised first; keeps 771 lines, 9 patches and two short CI entries |
| B3: stop after part A | nothing more changes |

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
| D4K traces | - | all change, see D5 |
| **D3AA traces** | - | **9 of 12 change**: 1 us in eight scenarios, up to 1.8 ms in `aux-chatter` (no golden) |
| yasimavr's own tests | - | 158 pass |

All suites pass with it [probed]. The D3AA's goldens pass at their 5 ms tolerance, so
the files stay as they are. This is the one place where "D3AA stays byte-identical"
holds for the golden files and not for the traces; the user decides (Decisions, 2).

Reading TIFR at the moment of an overflow could also lose the flag. With 0029 this no
longer happens (0 of 1,020 phases, 90 before) [probed], so it gets no patch.

### D3. What the comparison found, and what covers it afterwards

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
| Timer order after a clock change (0025, hit the X4) | `clkwdt.c`: 24 instead of 16 ms without 0025 | `clkwdt.c` | **gap; new `clktimer.c`** on the attiny1616: up to 31 ms between interrupts without 0025, at most 17.7 ms with it |
| Timer queue (0029) | **new `timerq.c`** | shares the core; the light has no such case | **new `timerq.c`** for both chips |
| Interrupt enabled with its flag set | **new `ovfflag.c`**: 30 clocks, simavr 342 | [assumed] the light does not do it | - |

A first version of `clktimer.c` that watched the periodic interrupt did not fail
without 0025; the one that watches TCB0 does. Until now, only one X4 golden and the
host comparison guarded that error.

`e2e` tests that need both emulators become tests of yasimavr against the same
datasheet value: no program goes, apart from the runs in simavr.

### D4. What replaces the second opinion

Nothing replaces it fully. For the D4K and the D4S these remain:

1. the datasheet programs of D3, one per peripheral the firmware uses;
2. the goldens, which show a change but not whether the first recording was right;
3. the end of the run on everything that is not modelled;
4. a last cross-check on the tagged commit (group 3), archived with its numbers;
5. for the shared core only, the comparisons of X4 and D3AA. They did not show D2.

Not covered: an error in a rule nobody has written a program for. A real attiny1634
and attiny85 running the same programs would be better than any emulator. It would
also settle what the datasheet leaves open: TCNT0, 13 or 13.5 clocks. Proposed as a
later change.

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

**Decision proposed:** record all 16 goldens once, after 0029 and 0030. Two D4K files
must change. If the others stay, they keep up to 1.2 of the 5 ms as an old offset.

### D6. Names

`avr` is the name to use; `yasimavr` stays as its second name, as on the X4 and D3AA
today. `simavr` fails with `backend_unavailable`. The build record still names the
emulator. `--backends` of `asil compare` stays, with `host` and `avr`. The key
`goldens` under `[yasimavr]`, both `[yasimavr]` tables, and the `[compare]` tables of
the D4K and D4S go; their goldens stay in `golden/`.

### D7. What goes, stays and moves

| | |
|---|---|
| Goes | `backend/simavr/` (771 lines, 9 patches with 277), `simavr.lock`, `--simavr-test`, `SIMAVR_DIR`, the simavr checkout in the CI setup, `TestD4KSuiteYasimavr`, `TestD4KSameReadings`, `TestD4KCompare`, `TestD4SCompare` |
| Stays | `backend/boards.def`, `backend/avr-image.sh`, `backend/attiny1634/test/`, `backend/attiny85/test/`: shared, and yasimavr needs them |
| Moves | the explanation of time, grants and outputs from `backend/simavr/main.c` to `backend/yasimavr/bus.cpp`, which only points there |
| Edited | comments in `chips.cpp`, `*_outputs.def`, `refuse.c`; `protocol/PROTOCOL.md`; README; `docs/initial-idea.md` |
| License | nothing to remove: the README has no simavr attribution, and the files are ours or patches [read] |

`docs/spikes/avr-emulator.md` and the archived changes stay as history. In
`docs/initial-idea.md`, "Breadth" is P9 today and "Fuzzer" P10; they become P10 and P11.

### D8. Upstream drafts

They are the user's to post, and none is deleted. The five simavr drafts are real
copies and survive. **Four patches would be lost** with `backend/simavr/patches`:
`watchdog-wdce-period`, `watchdog-wdce-write`, `adc-reference-change`,
`adc-running-prescaler`. Part A copies them to `docs/upstream/` and adds a text for each,
for the interrupt error (text and program; the correction made here is an experiment
and no clean patch) and for 0029. The yasimavr drafts are links to
`backend/yasimavr/patches/`; 0026 to 0028 have none yet and get one.

**Proposal:** keep them in place, with one line on top: "simavr was removed from this
bench; to check a draft, use the tag of D9". Alternative: move them to
`docs/upstream/simavr/`.

### D9. Bringing simavr back

- An annotated tag **`last-with-simavr`** on the merge of part A, pushed with it.
- The removal is **one commit of its own** that touches nothing else, so
  `git revert` finds it. Goldens and CI are separate commits.
- The README names the tag and the commands to compare on it.

At the tag everything works as it does today, as long as GitHub serves the pinned
simavr commit and PR #148. A revert on a later `main` gets harder with each change to
`build-fw.sh`, `lifecycle` and the manifests [assumed, not tried].

### D10. CI

Seconds per job in the last four complete runs (52159612001, 52159612244, 52159615666;
cold emulator cache: 52157897565):

| Job | Warm | Cold | After, estimated |
|---|---|---|---|
| `test` | 598 to 724 | 614 | about 420 to 540: `TestD4KSuiteYasimavr` takes over 180 on the runner |
| `e2e-golden` | 310 to 500 | 390 | less by two comparisons and one emulator's builds |
| `sil` D4K | 130 to 140 (simavr) | 109 | about 200 to 300 (yasimavr) |
| `sil` D4S simavr | 83 to 146 | 115 | gone |
| `sil` D4S yasimavr | 178 to 265 | 199 | unchanged |
| `compare` D4K | 78 to 189 | 143 | gone |
| `compare` D4S | 73 to 123 | 201 | gone |
| `compare` X4, D3AA | 53 to 158 | 145, 124 | unchanged |

**Decision:** the D4K suite in yasimavr is the `sil` entry of the D4K and nothing else.
It is then the main suite and needs its own report. The estimate for it scales the
D4S's real times by the local ratio of the two suites (140 to 124 s). Locally the D4K
suite takes 140 s in yasimavr and 81 s in simavr [probed].

## Decisions of the user

| | Decision | Recommendation |
|---|---|---|
| 1 | Is simavr still removed, with D1 and D2 known? (group 4) | Part A in any case; then lean to B2, keep it for the comparison |
| 2 | The D3AA's traces move by 1 us, up to 1.8 ms in `aux-chatter` | Accept; golden files unchanged |
| 3 | Goldens: all 16, or only the two that fail | All 16, once |
| 4 | simavr drafts: keep in place or move | Keep in place |
| 5 | Tag `last-with-simavr` | Yes, pushed with part A |

## Risks / Trade-offs

- **An unknown error in yasimavr stays hidden on the D4K and D4S.** → D4; the choice
  in group 4; later, the programs on a real chip.
- **Goldens could freeze a wrong timing.** → Each change has a cause in D5; the two open
  points are named in the README.
- **0029 changes the core for all chips.** → Part A repeats all suites and comparisons.
- **The D4K suite is slower in CI** than in simavr. → Limit in the spec is 5 minutes;
  stop and ask above it.
- **Two PRs instead of one.** → Part A has its own value and can stand alone.

## Migration Plan

Part A, tag, decision, part B. Rollback of part B: revert its merge; of part A:
revert its merge, which returns the D3AA's traces to today's.

## Open Questions

- TCNT0 = 0 in phase-correct mode, 13 or 13.5 ADC clocks, and the 8 us after a sleep on
  the D4S: only a chip can tell.
- The text of the attiny1634's datasheet on pending interrupts (chapter 4.7) is from
  memory; no copy was at hand. Task 2.3 checks it.
