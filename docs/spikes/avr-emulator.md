# Spike: AVR emulator as a second firmware backend

2026-12-25. ToyKeeper only trusts tests that run AVR code (comment on
upstream PR #166, 2026-04-29) and names PR #148 (simavr) as the likely
direction. Question: can our scenarios drive the real AVR firmware in
simavr, and does that find what the x86 host build cannot?

Moved here when change `p5-simavr-attiny1634` replaced the spike's code with
`backend/simavr/`; the original files are in commit `173d432`. Text marked
"P5" was added then, text marked "P8" with `p8-yasimavr-attiny1634`.

**Answer: yes and yes.** `simavr-bus.c` puts an unmodified attiny1634
image behind the sim-bus. `asil run` drives it with the existing scenario
files and no change to the Go code. A 16-bit overflow that leaves the host
trace byte-identical breaks the ramp on AVR.

Firmware: `hank/emisar-d4k-3ch` (0151, the light of PR #148) from the lock
commit `3627788`. simavr `56ceb63`.

## Results

| Check | Result |
|---|---|
| PR #148 as is, upstream simavr | 18 of 18 pass, 9 to 20 s per suite |
| same, `avr->sleep = NULL` | 18 of 18 pass, 3 to 5 s (simavr sleeps in real time by default) |
| our 7 golden scenarios + aux-chatter on simavr | all run to the end; up to 190 s of light time in at most 0.6 s |
| 180 s in turbo | 5.3 s |
| `int16-canary.patch` on the host (D3AA) | trace byte-identical to the unpatched build: invisible |
| `int16-canary.patch` on AVR (D4K) | stepped ramp 21/50 instead of 10/30/50/70/90/110/130 |
| UI state, level, voltage, temperature | read from RAM through the ELF symbols, no firmware change |

Host and AVR were compared on two different lights, because the host build
has no attiny1634 model. The canary is in shared UI code.

## Problems found on the way

1. **PR #148 voltage model is wrong.** It uses 47/238 times an
   "EXPERIMENTAL" factor 3, which saturates the ADC: the firmware reads
   4.62 V for 2.9, 3.3, 3.7 and 4.2 V. The firmware expects 1/4.3
   (`arch/attiny1634.c`); with that and the inverse of `VOLTAGE_SLOPE` it
   reads all four voltages correctly.
2. **PR #148 temperature model is wrong.** Set 25/30/40 C, the firmware
   reads 9/55/148 C. The sensor code is the temperature in kelvin. With
   that: 28/33/43 C (the constant +3 is the firmware's calibration offset).
   No test of the PR checks voltage or temperature, so both stay unnoticed.
3. **simavr: phase-correct 8-bit PWM overflows every 256 clocks, not 510.**
   The delta-sigma interrupt runs twice as often and slows everything.
   `simavr-phase-pwm.patch` (measured 511). With it, 17 of the 18 PR tests
   pass; `ramp_floor` fails. Likely cause: it takes one sample of the PWM
   registers at about level 29, where delta-sigma alternates between 0 and 1
   (level 101 of 128, so 0 about a fifth of the time). P5: the failure did
   not come back with the same patch; see `docs/upstream/README.md`.
   P5 found another one: **with an ADC prescaler of 128 a conversion takes
   256 instead of 1664 CPU clocks** (an 8-bit overflow).
4. **simavr ignores CLKPR.** The D4K runs at a quarter of the clock
   whenever it is lit (`QUARTERSPEED_LEVEL 255`). The backend models it (`NO_CLKPR=1` switches that off).

## Open: does battery check end early on a real light?

On AVR, 3C from off in Simple UI at factory settings (3.7 V) ends battery
check after 0.02 to 0.04 s without a blink, at all 8 click speeds tried.
Path: `smooth_steps_iter()` (fade-out) waits in `nice_delay_ms()`, which
processes the 3C event and changes the state; back in `loop()`,
`battcheck_iter()` runs with the delays still interrupted and requests
`off_state`. With `if (nice_delay_interrupt) return;` after
`smooth_steps_iter()` the readout blinks normally.

It needs the fade-out to be still running when 3C is recognised (about
0.35 s). In simavr it is; on the host build (D3AA without smooth POVD) the
fade-out ends about 0.08 s earlier and the readout works.

P5: the spike measured 22 ms for `nice_delay_ms(10)`, because of the two
simavr errors above. Counted from the disassembly and the datasheet it is
about 13 ms, and the emulator with both fixes takes 13.2 ms. Battery check
still ends early with that (entered at 8.720 s, left at 8.746 s). So this is a race in the code, but **not a confirmed bug**.
Test: a real attiny1634 light with factory reset, off, 3C.

### P8: the same in both emulators

2026-12-27. The D4K's unmodified image at 3.7 V in simavr and in yasimavr, 3C
from off in the Simple UI at factory settings, 16 start times 1 ms apart per
timing, so that they cover one tick:

| Press / period (ms) | Aborted, simavr | Aborted, yasimavr | Fade-out when battery check begins |
|---|---:|---:|---|
| 40 / 90 | 16 of 16 | 16 of 16 | running |
| 50 / 100 | 0 | 0 | over |
| 60 / 120 | 16 of 16 | 16 of 16 | running |
| 60 / 150 | 16 of 16 | 16 of 16 | running |
| 80 / 160 | 16 of 16 | 16 of 16 | running |
| 100 / 200 | 0 | 0 | over |
| 100 / 250 | 0 | 0 | over |
| 130 / 260 | 0 | 0 | over |

- **The emulators agree in all 128 pairs of runs.** An abort comes 28 ms after
  the start of battery check in simavr and 31 ms in yasimavr. In between, the level
  jumps between 0 and 50 more than 30 times.
- **It depends only on the fade-out:** battery check ends early exactly when the
  fade-out of the last click still runs. How long it runs depends on the level
  the clicks reached and on the click rhythm. With 50/100 it is over 11 ms before
  battery check begins, with 40/90 it is not. So "at all 8 click speeds" above
  does not hold for these timings; the spike did not note which ones it used.
- **The correction above works:** with `if (nice_delay_interrupt) return;` after
  `smooth_steps_iter()`, all 256 runs show the readout, also those in which the
  fade-out still runs.

**Measured:** the firmware's behaviour in two emulators that were written
independently of each other, with the CPU's clock and the watchdog exact.
**Not measured:** a real light. There the CPU and the watchdog run on
two separate RC oscillators, neither of them exact, which moves the fade-out
against the clicks. The draft in [`docs/upstream/`](../upstream/README.md) says
what a real light must show.

## yasimavr 0.2.0 for the attiny1616 (X4, 0461)

The unmodified firmware boots, but the RTC periodic interrupt never fires, so
the UI has no clock. Solved in a later spike: [yasimavr-x4.md](yasimavr-x4.md).
`yasim_probe.py`. avr32dd20 is not supported by either emulator (P7 added it to yasimavr, P8 the
attiny1634).

## Limits

- Outputs are sampled every 100 us; the host build reports every write.
- No plant model for the D4K, so the plant scenarios did not run.
- Timing below about 20 ms is not validated against hardware.
- aux-chatter ran, but its voltage is tuned to the D3AA threshold; the
  result (no colour change) says nothing about the D4K.
