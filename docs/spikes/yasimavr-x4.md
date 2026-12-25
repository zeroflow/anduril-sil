# Spike: yasimavr as AVR backend for the attiny1616 (X4, 0461)

2026-12-25. yasimavr 0.2.0 (`4b6c7c5`, GPL-3.0), unmodified 0461 image from
the fork commit in `anduril.lock`. Code: `spike/yasimavr-x4/`.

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

## Rebuild

Apply `patches/` to yasimavr `4b6c7c5`, install it into a venv (needs g++,
sip, libelf headers). Compile `bus.cpp` with the fork's
`arch/host/runtime/{bus,simbus_codec,noise}.c` into `libbus.so`, linked to
`libyasimavr_core` and `libyasimavr_arch_xt`. Put it next to `launch.py`,
`avr.elf` and `avr.nm`, and pass a wrapper for `launch.py` to
`asil run --fw=`. There is no build script yet.
