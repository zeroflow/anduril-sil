# Design

## Context

The motivation is in proposal.md, the requirements in the spec deltas.
Checked while planning (2026-12-24, fork `e6ec6f0`):

- **The firmware compiles.** `ui/anduril/anduril.c` for 0461 builds for the
  host with 0 errors and the same two known warnings as other targets. It
  needed only a header selection and two pin names (`PB0`, `PB1`) in
  `arch/host/include/avr/io.h`.
- **The device header works.** `gen/rewrite_header.py` takes
  `iotn1616.h` unchanged: 39 instances, 448 layout pairs, 0 unexplained
  literals.
- **No fork hook is needed.** 0461 has no busy-wait on an ISR flag. Its
  `while` spins wait on hardware status bits that read 0 in the model. The
  exception is `while (1) {}` in `reboot()` (D4).
- **Interrupts:** port C is vector 5, the PIT 7, the ADC 20.
- **What is tied to the avr32dd20 today:** the DFP path, `__AVR_...__`,
  `MCU` and `ATTINY` defines in `build-host.sh`; `avr/io.h`; the DFP copy
  in `build-fw.sh`; the unit tests (`unit_io.c`, `unit_periph.c`). The Go
  side has no register names in code except the golden deny-list and the
  default target.

## Goals / Non-Goals

**Goals:**

- A second MCU family without a second runtime.
- The D3AA results do not move: byte-identical traces.
- The two replays are the proof that the new model shows real bugs.

**Non-Goals:**

- Exact lumen or temperature prediction for the X4 Stellar.
- Buck/FET drivers, other attiny1616 boards, the attiny1634.
- PWM waveforms of the aux LEDs. Registers are reported, not decoded.
- Charging and powerbank behaviour. The PA4 host-enable pin is reported
  as part of port A.

## Decisions

### D1. Shared peripheral code, one file per MCU

Both parts have the same port, VPORT, PIT, sleep and interrupt-flag
design. `arch/host/mcu/avr32dd20.c` is split:

- `mcu/avrxt.c`: ports and strobes, pin sense, PIT, sleep mode, interrupt
  request and delivery, ADC start, stop and free-run
- `mcu/avr32dd20.c`, `mcu/attiny1616.c`: port list, switch pin, vectors,
  clock, reference voltages, conversion time and result, reset values,
  output list

The split is its own commit, before any attiny1616 code. Its gate is that
all D3AA suite traces are byte-identical.

- **Alternative, copy the file:** quicker, but every later fix would be
  needed twice. P6 adds many targets of both families.
- The attiny1634 (P5) has classic AVR registers and will not use
  `avrxt.c`.

### D2. Build per family

`build-host.sh` takes the values from `bin/detect-mcu.sh`, which already
knows the attiny. A small table maps the MCU to its DFP directory, header
name and device define:

| MCU | DFP | Header | Define |
|---|---|---|---|
| avr32dd20 | `arch/dfp/avrdd` | `ioavr32dd20.h` | `__AVR_AVR32DD20__` |
| attiny1616 | `arch/dfp/attiny1616` | `iotn1616.h` | `__AVR_ATtiny1616__` |

`build-fw.sh` copies only `include/` of the installed DFPs instead of the
whole pack. The attiny1616 pack alone is 130 MB, and it would be copied
into every build directory. `--test` builds and runs the unit tests once
per family. The fake firmware stays on the avr32dd20.

### D3. Battery sensing: a third kind with calibration

The 0461 converts the internal 1.5 V reference with VDD as the ADC
reference, so a sample is `1024 * 1.5 / VDD`: a higher battery gives a
lower code. `boards.def` gets:

    BOARD_INTREF("fireflies/lume-x1/attiny1616", 1017, 5)

The two numbers are the target's `VOLTAGE_SLOPE` and `VOLTAGE_OFFSET`
(cV). The model applies their inverse:

    vdd_seen = (vbat - 0.05) * 1024 / 1017

- **Why the inverse:** the firmware's calibration corrects an error of the
  real board. With an ideal model the firmware would read 3.7 V as about
  3.72 V. The bench should show what a calibrated light shows.
- **Consequence:** the bench cannot find a wrong calibration value. Only
  real hardware can (D9).

### D4. ADC, references, reset

- **ADC:** 10-bit samples, clamped to 1023, summed over `SAMPNUM`. Seeded
  noise applies per sample, as today, and its unit is one step of the
  10-bit sample. The initial delay (`INITDLY`) counts for the first
  conversion.
- **Stopped conversion:** a conversion that is halted by sleep keeps its
  remaining time and does not complete on wake-up. The avr32dd20 code
  stores an absolute end time instead. `avrxt.c` uses the remaining time
  for both, if the D3AA traces stay identical. If they do not, the
  avr32dd20 keeps its behaviour and the difference is written down here.
- **`VREF.CTRLA`** holds the DAC reference (bits 0 to 2) and the ADC
  reference (bits 4 to 6). The output list gets an optional mask, and the
  register is reported as `reg.vref_dac0refsel` and
  `reg.vref_adc0refsel`. Otherwise every ADC channel switch would show up
  in goldens as an LED drive change.
- **Reboot:** the attiny1616 reboots by arming the watchdog and spinning
  in `while (1) {}`, which never reaches a time point. The model ends the
  run with `reset` when a non-zero period is written to `WDT.CTRLA`.
  Anduril uses the watchdog for nothing else on this part.
- **Reset clock:** 20 MHz divided by 6 until `mcu_clock_speed()`. The sim
  time unit divides this exactly.

### D5. Light model of the X4 Stellar

The existing `dac-ranges` driver fits: the ranges are matched from high to
low (PB4, PB5, PA7), the DAC has 8 bits without shift, the boost enable is
PB3. There is no clamp pin, so the power-off invariant is
`not_applicable`.

The sense resistors are not published. The ramp table fixes their ratios,
because the current must continue smoothly where the path changes:

| Step | DAC volts before and after | Ratio of the paths |
|---|---|---|
| level 9 to 10 | 2.49 V to 0.026 V | path 1 : path 2 = 122.9 |
| level 50 to 51 | 2.49 V to 0.030 V | path 2 : path 3 = 88.9 |

With 5.5 A at level 150 this gives 66 mA at level 51, 0.64 mA at level 10
and 20 µA at level 1, rising at every level.

| Value | Choice | Source |
|---|---|---|
| Top current | 5.5 A at 6 V | loneoceans' "conservative output", BLF thread 65319 |
| LEDs | 4 x FFL351A, 2S2P | count from reviews; 2S2P inferred from the 6 V output |
| Battery current at turbo | 11.8 A, check value | zeroair review 2024-10-18 |
| Light output | 2083 lm at turbo, 1160 lm at the highest step | same review; used to scale the LED model |
| Efficiency | 0.92 | estimate; the designer claims close to 95 % at 5 to 20 W |
| Heat capacity | about 85 J/K in total | 95 g without cell, aluminium |
| Input limit, cut-off voltage, conductances | estimates | no source found |

`led.parallel` is a new optional key, default 1. It is the smallest change
that keeps the LED tables per LED.

### D6. Sleep voltage invariant

The aux colour is the only output that shows the measured voltage during
sleep, so the check is on the colour. The rule needs no thresholds:
`sleep_voltage = true` in the manifest promises that each scripted `vbat`
step crosses a colour threshold, and the check asks for a hue change
within 10 s. In sleep the firmware measures about every 2 s after the
first 8 s and moves its value by 1/8 of the difference per measurement, so
a step must go well past the threshold to show in time.

The scenario locks the light (4C), which shows blinking voltage colour by
default on this light. It then steps `vbat` 4.0, 3.6, 3.2 V, 30 s apart.
The plan had 3.4 V as the last step. On the lock commit the colour follows
that step only after 16 s, because 3.4 V is just past the 3.5 V threshold and
the sleep low-pass is slow. That is intended firmware behaviour, so the
scenario steps to 3.2 V (5.6 s) and the 10 s limit stays.

### D7. Replays

- **Sleep voltage.** The history: `847485c` made all MCUs measure in "ADC
  noise reduction" sleep. The attiny1616 has no such mode, so the ADC did
  not run; `aa4c627` fixed that two hours later. The code has since moved
  from `fsm-standby.c` to `arch/attiny1616.c`, so a reverse patch of
  `aa4c627` cannot apply. The patch
  `attiny1616-sleep-adc-mode.patch` changes `mcu_adc_sleep_mode()` from
  `SLEEP_MODE_STANDBY` to `SLEEP_MODE_PWR_DOWN`. This re-creates the
  effect in current sources: the ADC is stopped while the firmware waits
  for it. The replay's reference says that it is a re-creation.
- **Canary.** The existing patch `aux-hysteresis-048f504.patch` applies to
  shared UI code. 0461 needs its own chatter scenario, because its
  switching voltage differs from the D3AA's by the ADC path.
- Replay files are flat in `suite/replays/`. The new ones are
  `x1-sleep-voltage.toml` and `x1-aux-chatter-canary.toml`.

### D8. Suite, goldens, CI

- The scenarios start as copies of the D3AA ones, adapted where Fireflies
  defaults differ: stepped ramp, rainbow aux when off. After a factory reset
  the Simple UI caps 2C at level 110, so the turbo and plant scenarios first
  leave it (10H) and press 2C twice to reach level 150.
- The golden deny-list matches `reg.vref_adc0ref` as a prefix, so it also
  covers `reg.vref_adc0refsel`. No per-family list is needed.
- The CI matrix gets the second target. Its artifact is
  `sil-fireflies-lume-x1-attiny1616`.

### D9. Hardware comparison sheet

`docs/hardware-checks/x4-stellar.md` lists bench predictions with a
column for the real light: model number in the version check, battery
check reading against a multimeter, lockout colour at known voltages, the
number of ramp steps, and whether turbo steps down.

The maintainer's light has been reflashed from the stock firmware to
ToyKeeper's Anduril (confirmed 2026-12-24), so the sheet applies to it.
The version check still comes first: it records the model number (0461
expected) and the build date. The maintainer reports the newest 0461 build.
Release `r2026-12-11` and the lock's upstream base `4154e46` differ only in
README, a flash script, `lume10` and the D3AA hwdef, not in 0461 sources. Reflashing is the maintainer's decision and not part
of this change.

## Risks / Trade-offs

- **[The split changes D3AA behaviour]** → Its own commit, gated on
  byte-identical traces, before new code lands.
- **[Division by zero stops the host]** The VDD formula divides by the
  raw reading. On AVR that gives a large number; on x86 it raises SIGFPE.
  A reading of 0 is possible only if a voltage is computed before the
  first voltage conversion. → The boot scenario covers it. If it happens,
  it is a firmware finding to report, not something to hide in the model.
- **[The canary does not chatter on 0461]** The ADC path and resolution
  differ. → Sweep for the switching voltage first, as in P3. If the lock
  commit does not chatter at 20 mV jitter, stop and bring the result to
  the maintainer. The spec then needs a change, not a tuned scenario.
- **[The power-down patch does not stall the measurement]** → D4 keeps
  the remaining time of a stopped conversion, as the part does. A C unit
  test proves it before the replay is written.
- **[Plant values are estimates]** → Every estimate is marked in the
  file. Tests check directions and the one measured battery current, with
  a 15 % margin.
- **[Longer CI]** Two targets with three builds each. The matrix runs
  them in parallel.

## Migration Plan

1. Fork: split commit, build per family, attiny1616 model, unit tests.
2. Checkpoint: push the fork, move `anduril.lock`.
3. anduril-sil: plant, invariant, suite, replays, goldens.
4. CI matrix, README, hardware sheet.

**Rollback:** set `anduril.lock` back to `e6ec6f0` and remove the matrix
entry. The D3AA suite does not depend on the new files.

## Open Questions

- The exact LED wiring and sense resistors of the X4 Stellar. They only
  change data in one TOML file.
