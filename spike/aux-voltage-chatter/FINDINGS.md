# Spike: aux voltage colour chatter (D3AA)

2026-12-18. Question: can the bench show the known "aux voltage colour
flickers at a threshold" bug (docs/initial-idea.md, canary bug), and does
the fix on fork branch `fix-aux-voltage-hysteresis` (048f504) remove it?

**Answer: yes and yes.** With a noisy battery voltage around the green/cyan
threshold, the lock commit changes colour up to 14 times a minute; with the
fix it never changes. The fix still switches on a real voltage change, with
a band of about 90 mV instead of 14 mV.

## Setup

- Firmware: D3AA host build of the lock commit `04a0c1b` (`base`), and the
  same commit plus the `ui/` diff of 048f504 (`fix`). `build.sh`.
- Scenario (`gen.py`): erased EEPROM, 4C at 3 s into lockout. Hank's
  factory lockout aux mode is blinking + voltage colour
  (`hw/hank/anduril.h`), so the colour comes from `voltage_to_rgb()`, the
  function the fix changes. No config clicks needed. vbat is driven from
  the scenario from 10 s on.
- Readout (`analyze.py`): passive aux pins from the trace, R = PA3,
  G = PA2, B = PA0 (`mcu_set_auxrgb_power`: DIR/OUT off, input + pull-up
  low, DIR/OUT high). Dark blink frames are skipped; a change is a lit
  frame whose colour differs from the previous lit frame.
- No plant: vbat goes straight to the ADC model (noise-free, D3AA divider).
  The noise is in the scenario: a new gaussian vbat value every 100 ms or
  1 s. For scale: 1 ADC LSB is about 2.6 mV of vbat here (2.5 V ref,
  100k/430k divider), so sigma 5 mV is 2 LSB.

## Results

Sweeps, 1 mV per 2 s (`gen.py sweep`), first colour change:

| direction | base | fix |
|---|---|---|
| down 3.74 -> 3.56 V | cyan -> green at 3.655 V | cyan -> green at 3.615 V |
| up 3.56 -> 3.80 V | green -> cyan at 3.669 V | green -> cyan at 3.708 V |

Without noise the base also changes exactly once: a noise-free bench
cannot show this bug, and neither would a click-only fuzzer. (The nominal
threshold is 3.70 V; the measured voltage reads about 0.03 V high in this
model, so it switches near 3.66 V of true vbat.)

Noise around 3.659 V, 190 s, counted from 70 s on (`matrix.sh 3.659`),
colour changes / worst 60 s window:

| sigma | period | seed | base | fix |
|---|---|---|---|---|
| 2 mV | 100 ms / 1 s | 1, 2 | 0 / 0 | 0 / 0 |
| 5 mV | 100 ms | 2 | 6 / 6 | 0 / 0 |
| 5 mV | 1 s | 2 | 6 / 6 | 0 / 0 |
| 10 mV | 100 ms | 1, 2 | 4 / 4, 8 / 5 | 0 / 0 |
| 10 mV | 1 s | 1, 2 | 5 / 4, 6 / 6 | 0 / 0 |
| 20 mV | 100 ms | 1, 2 | 2 / 2, 8 / 5 | 0 / 0 |
| 20 mV | 1 s | 1, 2 | 17 / 14, 8 / 8 | 0 / 0 |

(5 mV seed 1 happened to sit on one side: 0 / 0 for both.) Base chatters
in 10 of the 12 runs from 5 mV on; fix: 0 changes in all 16 runs.

## What this means

- **The bench found a real, open, upstream bug and verified its fix.** This
  is the first evidence that it catches something beyond "the menu works",
  and it is the kind of evidence that can go upstream: a fix plus a
  reproducible before/after.
- **Environment noise is required.** The bug is invisible with a constant
  or slowly swept voltage. Seeded ADC noise (or vbat noise from the plant)
  is a prerequisite for this class of tests, not an extra. This supports
  the P6 idea of environment fuzzing, and it means the noise source should
  move from the scenario into the model (seeded, deterministic).
- **The fix costs lag.** The colour now trails the voltage by up to about
  40 mV in each direction. Worth stating in the upstream PR; with a 2-step
  hysteresis the colour can show the next-higher band for that long.
- **A regression test falls out directly.** Scenario + invariant "at most
  one colour change per 60 s with constant true voltage" separates base
  and fix cleanly (base: 4..14, fix: 0). Candidate for the first invariant
  in P3, on a fixed seed.

## Not covered (open)

- Hypothesis 2 (load-dependent limit cycle without noise: aux load times
  R_int shifts the measured voltage with the colour). Needs aux LED current
  in the plant; not tried.
- Smooth POVD (`voltage_to_rgb_t`, PWM): the fix does not touch it and it
  was not measured.
- Other targets: the ADC model hard-wires the D3AA divider
  (`arch/host/mcu/avr32dd20.c` `VBAT_DIVIDER`), so other avr32dd20 targets
  would read a wrong voltage. attiny1616/1634, where upstream saw the bug,
  have no host model yet.
- Thresholds other than green/cyan; the off-mode aux (needs 7C config).

## Reproduce

```
spike/aux-voltage-chatter/build.sh            # out/{base,fix}/anduril-host
make asil                                     # build/asil
spike/aux-voltage-chatter/matrix.sh 3.659     # noise matrix
python3 gen.py sweep 3.74 3.56 2000 --end-ms 400000 > out/sc/sweep-down.json
../../build/asil run -q --fw out/base/anduril-host --trace out/tr/x.ndjson out/sc/sweep-down.json
python3 analyze.py out/tr/x.ndjson --events
```
