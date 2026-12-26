# Design

## Context

P6 made yasimavr (pinned at `4b6c7c5`, still the head of upstream's `main` on
2026-12-26) the second backend of the X4 Stellar. Its chip families are mega0,
tiny0, tiny1, tiny2 and some classic AVRs. It has nothing for AVR-DA, DB or DD.

**What the D3AA image touches** (disassembly of the lock commit's image, 14121
bytes, avr-gcc 14.3.0, against the device header):

| Used | Only written 0 | Not used |
|---|---|---|
| clock, sleep, reset, PIT, ports A, C, D and their VPORTs, ADC0, DAC0, VREF, TCA0 in split mode, EEPROM, 16-bit temperature calibration, flash mapped into data space | TCB0, TCB1, TCD0, watchdog | MVIO registers, RTC counter, TCA interrupts, ADC window compare, USART, SPI, TWI, CCL, EVSYS, AC, ZCD |

The CPU runs at **12 MHz** from the internal oscillator, with its auto-tune bit
set, and at 3 MHz in short delays. Dual-voltage I/O is set in the fuses; the
firmware never uses the MVIO registers.

**Datasheet.** The AVR16/32DD14/20 datasheet is readable as HTML at
onlinedocs.microchip.com; the PDF is refused. Checked while planning:

| Fact | Datasheet | Host build |
|---|---|---|
| Conversion, 12 bit | 2 CLK_PER + n × ((13.5 + 2 + SAMPDLY + SAMPLEN) CLK_ADC + 2 CLK_PER), 33.3.3.4 | same, without the first 2 CLK_PER |
| EEPROM byte erase and write | 10.07 ms typical, table 38-8 | same |
| EEPROM access during a write | CPU halts, 11.3.2.1 and 11.3.2.3.5 | waits, but interrupts run |
| TCA split mode period after reset | 0xFF, 23.7.12 and 23.7.13 | 0, **wrong** |
| Oscillator start after standby / power-down | 24 us / 115 us typical, table 38-10 | not modelled |
| ADC clock | at most 2 MHz, table 38-25 | the firmware uses 3 MHz (a finding about the firmware) |

**Probe.** Existing yasimavr classes were edited in a scratch copy to the DD
register layout, with a chip description of about 80 lines. Nothing of it is
kept. EEPROM halts and most checks were missing. With it:

- All 10 suite scenarios ended with `bye`. The slowest single run without a
  plant took 0.6 s. All 10 on both backends took 10 s of CPU time.
- The ADC interrupt took 89 cycles (13299 times) or 90 (2464 times). P6
  counted 89 from the disassembly. A result came every 1024 cycles.
- With the time tolerances of P6, no change was too late or too early, up to
  the first difference of each channel. What differed is in D6.

## Goals / Non-Goals

**Goals**

- An independent check of the D3AA's host times, with each error corrected.
- Chip support that upstream could take.
- Backend code that takes the next chip as data.

**Non-Goals**

- Complete AVR-DD support, or other DD chips.
- A model of analog settling, brown-out, dual-voltage I/O or auto-tune.
- Fitting any number to a trace.

## Decisions

### D1. Backend selection and chip table

`bin/build-fw.sh` offers `host avr` for the avr32dd20, host first. Everything in
`bus.cpp`, `launch.py` and `build.sh` that is fixed to the attiny1616 moves to
one table per chip: emulator device name, RAM range, vector of the ADC
interrupt, NVM and reset addresses, EEPROM write time, reported registers,
button pin, supply and battery input, calibration bytes, fuses, CPU clock for
test programs. The list of reported registers comes from the fork's
`mcu/<mcu>_outputs.def`, as today.

- The X4's traces must stay byte-identical after this step.
- **Alternative, a second `bus.cpp`:** less work now, but P8 would make it four.

### D2. New classes instead of variants with switches

The DD's clock, EEPROM controller and ADC differ from the tiny ones in
registers, commands and timing. They become classes of their own beside the
existing ones, as yasimavr did for the tiny2's ADC. Existing chips cannot
change that way, and upstream can review them alone.

| Block | State in yasimavr | Work | New lines (estimate) |
|---|---|---|---|
| CPU core, interrupts, sleep, reset, watchdog | exists | description only; AVRxt timing by patch 0006 | 0 |
| RTC/PIT, TCA split, TCB, TCD, ports | exists | description only; patches 0001, 0002, 0004, 0008 | 0 |
| Clock | wrong registers | new class: internal oscillator 1 to 24 MHz, prescaler, status | 300 |
| EEPROM controller | wrong commands and timing | new class: EEPROM erase/write modes, CPU halt | 400 |
| ADC, 12 bit | wrong layout, range and timing | new class: single-ended, accumulation, left adjust, free running, delays | 550 |
| DAC, 10 bit | 8 bit only | variant with 16-bit data | 130 |
| VREF, calibration, fuse layout | configurable | description and small additions | 120 |
| Chip and family description, builder | missing | new files | 350 |
| Python bindings | per class | new files | 120 |
| Chip table, unlock check | attiny1616 fixed | changes in `backend/yasimavr` | 230 |
| **Total** | | | **about 2,200** |

Counted at the gate (task 2.5), with licence headers (22 lines per file):
clock 280, EEPROM controller 360, ADC 500, DAC, reference and signature row
300, chip description and builder 640 (of it 280 lines that name registers
for yasimavr's Python access), bindings and makefile 200, chip table and
unlock check in the bench 320. In total about 2,600, of it 2,200 without the
EEPROM controller. No change to the core library and no block that is not
listed here.

Tests come on top, about 350 lines of C and 350 of Go. For scale: yasimavr's
existing ADC is 570 lines plus its register header.

Of the P6 patches, 0003 (old EEPROM controller) and 0005 (tiny1 description) do
not matter here. 0007 (no start delay between free-running conversions) is
followed in the new ADC class.

### D3. Not modelled means the run ends

- **Peripherals without a model** are left out of the chip description. The core
  already ends the run on an access to an I/O address that nobody owns.
- **The new classes** check every write: a mode, command or bit without a model
  ends the run, naming the register. yasimavr would drop such bits silently.
- **The unlock sequence** (CCP) is not enforced by yasimavr. The backend checks
  it for the clock, reset and EEPROM registers: a write more than 4 instructions
  after the unlock, or without it, ends the run. The chip would ignore it.
- **Reused classes** (TCA, TCB, TCD, ports, RTC) keep their behaviour. Their
  modes that the D3AA does not use are not checked. The README says so.
- **Auto-tune** is accepted and has no effect: no external crystal is modelled,
  and the oscillator is exact.
- The ADC clock above 2 MHz is accepted, because the real light runs that way.
  It is noted as a finding for upstream Anduril, not posted.

### D4. Timing choices

- Typical datasheet values, as in the host build.
- **EEPROM halt:** avr-libc's update reads the byte before it checks the busy
  flag. On the chip that load halts the CPU, so for up to 10 ms no interrupt
  runs. The emulator models the halt. The host build delivers interrupts during
  its wait; if the comparison shows this, D6 applies.
- **Oscillator start after sleep** (24 us and 115 us) is not modelled, as for
  the X4. It is far below the tolerance. The README names it.
- **Initialization delay** is modelled before the first conversion.
- All pins of the DD can wake the chip from every sleep mode (18.3.3.1), so no
  rule for special pins is needed.

### D5. Feasibility gate

Group 2 builds the smallest set that boots: description, clock, ADC, reference,
DAC, and a stub that ends the run on an EEPROM write. The gate passes if the
unmodified image boots, ticks at 64 Hz awake, blinks at boot and turns on with
a click.

**Stop and ask** if any of this holds:

- the emulator code is above 2,700 lines at the gate (estimate without the EEPROM controller: 1,800), or is expected to end
  above 3,300 (1.5 times the estimate);
- yasimavr's core library, shared by all chips, needs a change;
- the firmware needs a block that D2 does not list.

The probe makes a failure unlikely.

### D6. When the comparison shows a host error

The order is fixed: find the cause, decide by the datasheet or the
disassembly which side is wrong, correct that side in its own commit, never
change a number to make traces match. An emulator error is corrected in our
patches. A host error is corrected in the fork under the rules P6 used for the
D3AA:

1. Every golden channel keeps its values in their order, apart from changes the
   commit explains.
2. Every time shift is explained by the corrected time plus one tick of 16 ms.
3. Invariants, replays and the known issue keep their verdicts.
4. The number has a source: datasheet, or a measurement on the AVR image that
   the disassembly explains.

**The user approves every correction that changes host goldens.** Expected from
the probe, with `short_us` = 190:

| Difference | Cause | Plan |
|---|---|---|
| Two period registers change to 255 only on the host, in every scenario | reset value 0 in the host model; the datasheet says 0xFF | correct the host |
| Boot load test: each level lasts one ADC result on the host (341 us), two on AVR (682 us); everything after it is 16 to 18 ms later | the code between two measurements takes longer than one result at 3 MHz, and the host charges none | correct the host, D7 |
| `lockout-4c`: other aux values after the press at 10.0 s | the press lies on a tick while the aux LEDs fade; the X4 had the same | move the clicks as in P6 |
| `plant-lvp`: `dbg.state` shows a pushed state for 484 us | code time, zero on the host | `short_us` = 500, D8 |
| `aux-chatter`: aux values from 0.47 s, and the colour at 141.2 s | probably noise around a threshold, sampled up to one tick apart; not analysed | analyse, then the user |

`plant-thermal` agreed without a thermal rule: the largest shift was 19.8 ms, at
71 % of its tolerance. `battcheck-3c` agreed: 135 ms at the end of its readout.

**Outcome (2026-12-26).** The first three differences are gone as planned. Two
points need the user:

- **`aux-chatter` is not noise.** The scenario runs without ADC noise, and its
  jitter is the same on both sides. Without noise the host keeps the fraction of
  each sample (`xt_adc_whole_steps` = 0 in the fork's `avr32dd20.c`); the
  emulator, like a converter, gives whole steps. With whole steps on the host, a
  trial, every aux channel of `aux-chatter` has the values of the AVR image, no
  time moves, and no golden channel changes. That is a further host correction,
  so it is not made and no exception is entered.
- **`short_us` = 500 does not work.** The first level of the load test starts
  after a delay, at any moment of the ADC's rhythm, and lasts 538 us on the host
  and 482 us on AVR. The limit drops it on one side. A number that fits would
  have to lie between 538 and 682; 600 passes in a trial.

With both, all twelve scenarios are the same without a listed difference. The
trial also finds the canary (`ramp-stepped`) and a missing interrupt time.

### D7. Code time in the boot load test

`quick_volt_measurement()` clears a flag and waits for the next result. On AVR
the code between two waits takes more than 1024 cycles, so the result that
arrives meanwhile is lost. A hook at the start of that function lets the host
charge a fixed number of cycles; interrupts are delivered during it. Outside
the host build the hook is empty, like `HOST_SPIN()`. The number is measured
once on the AVR image. Its exact value hardly matters: any value between 1024
and 2048 minus the interrupt gives the same steps.

- **Alternative, leave it and list the difference:** `dbg.level` would differ
  from the first 60 ms on in every scenario, and a listed difference covers
  everything after it. The comparison would be blind for the level.
- **Alternative, skip the boot in the comparison:** hides real boot errors.

### D8. Limits of the comparison

`tolerance_ms` 20, `awake_percent` 5 and `carry_ms` 1000 as for the X4.
`short_us` = 500 for the D3AA, because pushed states last up to 484 us there. It
works only after D7: today the host's load test steps last 341 us and would be
dropped on one side only. No thermal rule is planned, because the probe did not
need one. Any further exception is the user's decision.

### D9. Suite, goldens and acceptance tests

- `[avr]` starts with the X4's numbers: golden tolerance 5 ms, settle time
  200 us. The settle time may have to rise to 500 us, for the reason in D8. It
  only makes the checks ignore short states on AVR runs, so it is measured first
  and then presented to the user.
- **`ramp-stepped`** joins the suite, with goldens for both backends and the
  16-bit canary as an e2e test on four builds.
- **`sleep-voltage`** joins the suite without a golden. It makes sense on this
  chip: the firmware measures in standby, with the ADC allowed to run there.
  There is no sleep voltage replay: upstream's bug was on the attiny1616, and a
  second made-up patch would prove little.
- Both existing D3AA replays and the known issue run on both backends.
- New clicks lie mid-tick (7 to 8.5 ms from a multiple of 15.625 ms) and outside
  aux fades, as in P6.

### D10. CI

The `sil` matrix gets the D3AA on AVR, and `compare` becomes a matrix of two.
The cached emulator serves both chips, since it is one build. Estimated from the
probe: the D3AA's AVR suite takes well below a minute on 4 cores, and a fresh
yasimavr build about 1 to 2 minutes (64 s here). The limit in the spec stays at
5 minutes. Task 7.2 measures it.

### D11. Upstream drafts

The chip support is cut into patches that build and pass yasimavr's own tests
in order: 0009 clock, 0010 EEPROM controller, 0011 ADC, 0012 DAC and
reference, 0013 chip description with calibration and fuses. They need 0006
for correct instruction times, which its text already covers. Each draft in
`docs/upstream/` names its test program and the datasheet chapter. The code
follows yasimavr's style and licence header. Bench-specific code (chip table,
unlock check) stays out.

## Open decisions for the user

The plan follows the defaults. A different answer changes the tasks named.

| Decision | Default | Changes |
|---|---|---|
| Backend of the D3AA without `--backend` | `host` | 1.2 |
| Correct the boot load test in the host build; all 7 D3AA host goldens move by up to one tick more | yes | 5.3, 5.5, 5.6 |
| Correct the timer reset values; one line leaves every D3AA host golden | yes, in the same update | 5.2, 5.5 |
| Move the clicks of `lockout-4c` | yes, as for the X4 | 5.4 |
| `short_us` = 500 for the D3AA | yes, after the load test is corrected | 5.6 |
| `aux-chatter` in the comparison | list the aux channels from the first noise-caused change on, if the analysis confirms that cause | 5.6 |
| Add `ramp-stepped` and `sleep-voltage` to the D3AA suite | yes | 4.3, 4.4 |
| Does a failed D3AA comparison fail CI | yes | 7.1 |

## Risks / Trade-offs

- **Both sides share a wrong assumption,** because host and emulator read the
  same datasheet → conversion rate and EEPROM time are confirmed only as far as
  the datasheet is right. The interrupt time and the code time are independent.
  Only a real D3AA can settle the rest.
- **The new models are larger than estimated** → limits in D5.
- **The EEPROM halt shifts ticks in `aux-config-7c`** → D6; probably within
  tolerance, since the PIT period is longer than one byte.
- **The load test correction moves a scenario across a tick** → rule 1 of D6
  shows it; stop and ask.
- **The X4 changes through the chip table** → byte-identical traces are the
  condition of task 1.2.
- **The online datasheet moves or changes** → test comments name chapter and
  table, not only the link.
- **A compiler update changes 89 cycles or the load test** → e2e tests measure
  both.

## Migration Plan

Groups 1 to 4 add a backend and scenarios. Group 5 changes D3AA host results.
Going back means resetting `anduril.lock` and the D3AA goldens. Removing the two
CI entries and the manifest's `[avr]` and `[compare]` disables the backend.

## Open Questions

- Does the real D3AA take 683 us per level in its boot load test? A light sensor
  or a scope on the LED could show it: about 50 ms for the whole ramp instead of
  25 ms.
