# Spike: yasimavr as AVR backend for the attiny1616 (X4, 0461)

2026-12-25. yasimavr 0.2.0 (`4b6c7c5`, GPL-3.0), unmodified 0461 image from
fork commit `3627788`.

**Built since** in change `p6-yasimavr-attiny1616`: the backend is in
`backend/yasimavr/`, its use in the README ("AVR firmware in yasimavr"), the
drafts for yasimavr in `docs/upstream/`. The spike's code is gone. What the
change found to be different is in "Corrections" below; the rest of this page is
as written then.

**Result: it works, with five patches to yasimavr.** All 11 X4 scenarios run
to the end, including turbo, LVP and thermal with the plant model.

## Why the clock did not run

yasimavr's RTC sets up its counters but never schedules them, so neither PIT
nor RTC ever interrupts. Once scheduled, they ran 1.75 times too fast,
because the timer counts CPU cycles as cycles of its own 32 kHz clock.

| Patch | Fixes |
|---|---|
| 0001 | RTC/PIT never scheduled; a shorter PIT period only took effect after the counter wrapped (first click after sleep lost) |
| 0002 | timers in another clock domain count at the wrong rate |
| 0003 | EEPROM writes: refused by the flash access check, then "Timer not initialised" |
| 0004 | console register defaults to address 0, which swallows writes to VPORTA.DIR |
| 0005 | attiny 1-series: ports listed twice, ADC1 on ADC0's vectors |

`test/` holds small AVR programs for 0001-0004 without Anduril (`count.py`,
`regs.py`). yasimavr's own 158 tests pass with all patches; none of them
covers the RTC. Nothing is posted upstream.

## Comparison with the host build

- `dbg.level` has the same value sequence in 10 of 11 scenarios. Times differ
  by up to 17 ms at the start (one PIT period), so the host goldens do not fit;
  this backend needs its own.
- `asil check`, golden tolerance and settle time as for the D4K: level_zero,
  never_stuck, sleep_off and sleep_voltage pass in every scenario, aux_chatter
  is found as the known issue. The replay with the hysteresis fix passes.
- 16-bit canary (`ramp-stepped-x4.json`): host trace byte-identical with and
  without the patch; on AVR the steps go 10, 30, 50, 21, 50, 21 ... instead of
  10 to 130.
- **battcheck-3c differs, and the host build is the one that is off.** Same
  digits, but the host blinks about 16 % too fast. While awake the ADC
  interrupts 11100 times per second at 114 cycles each, 13.5 % of the CPU plus
  entry and exit; the host build charges nothing for it. On AVR
  `nice_delay_ms(1)` takes 1.00 ms, on the host 0.845 ms.
- **Replay x1-sleep-voltage does not find its bug here.** The firmware is awake
  about 0.4 ms per sleep tick and a conversion takes 0.09 ms, so the ADC, paused
  in power-down, finishes while awake. The patch re-creates the old bug only
  for a CPU that needs no time. Real silicon was not checked.

## Speed

plant-thermal (107 s simulated): 13 s, about 8 times real time; host 1.2 s.
The whole suite took 29 s.

## Limits

- avr32dd20 (D3AA) is not supported; it would need a new chip description.
- Seen while reading, not fixed: `PRESCALER_MAX 32678`, `m_clk_mode |
  PIT_Enabled` (always true), the second `set_prescaler` in the RTC's else branch.
- ADC results are set to the host model's codes, not derived independently.

## Corrections (P6)

- **Interrupt load.** The ADC interrupt takes 109 cycles, entry and exit
  included, not 114. The spike ran with the instruction timing of the classic
  AVR (patch 0006). A result comes every 832 cycles, not 842 (patch 0007), so
  the interrupt takes 13.1 % of the CPU, not 13.5 % plus entry and exit.
- **battcheck-3c.** The missing interrupt time was the cause: with it, the
  blink period on the host is 413 ms (359 before) and 423 ms on the AVR image.
- **Conversion time.** The host model's 832 cycles for the X4 are right. For the
  D3AA it was too short (a conversion takes 13.5 ADC clocks, 2 more for the
  sample and 2 CPU cycles by the data sheet of the family); corrected in the fork.
- **Replay x1-sleep-voltage.** The bug does show on this backend when the
  measurement takes longer than the light is awake (12.5 ms against 6.4 ms
  in 16 sleep ticks). The replay's patch now makes it so on both backends.
- **`reg.tcb0_ctrla`** differed because yasimavr dropped the SYNCUPD bit
  (patch 0008). The remaining differences of aux registers in `aux-chatter`
  are states of less than 200 us between two register writes.
