# Design

## Context

See proposal.md - Why. Facts from the feasibility review that shape the
approach (Anduril at `71fe301`):

- Build: single translation unit `ui/anduril/anduril.c`, flags
  `-std=gnu99 -fgnu89-inline -fshort-enums -DCFG_H=<target>
  -DMCUNAME=avr32dd20 ...` (`bin/build.sh`, `bin/detect-mcu.sh`).
  `arch/mcu.h` pulls in `avr/eeprom.h`, `avr/interrupt.h`, `avr/io.h`,
  `avr/power.h`, `avr/sleep.h`, `avr/wdt.h`.
- `arch/dfp/avrdd/include/avr/ioavr32dd20.h` defines every register twice:
  as a struct cast on a literal address (`#define PORTA (*(PORT_t *)
  0x0400)`) and as an SFR macro (`#define PORTA_OUT _SFR_MEM8(0x0404)`).
  The D3AA hwdef mixes both (`DAC0.CTRLA` next to `DAC0_DATA`).
- No inline asm in `fsm/`, `ui/`, `arch/`, `hw/`; asm lives only in the
  avr-libc headers, which the spike replaces.
- Every busy delay ends in `_delay_loop_2(n)` (`nice_delay_ms`,
  `delay_4ms`, `delay_zero` in `fsm/events.c`, `arch/delay.h`).
- Interrupts: `ISR(WDT_vect)` (= `RTC_PIT_vect`) in `fsm/wdt.c`,
  `ISR(ADC_vect)` (= `ADC0_RESRDY_vect`) in `fsm/adc.c`,
  `ISR(SWITCH_VECT)` (= `PORTA_PORT_vect`) in `fsm/pcint.c`.
- Spin-waits on external events without a delay call:
  `hw/hank/emisar-d3aa/hwdef.c:220` `while (! irq_adc) {}` (weak-battery
  test at boot) and `fsm/standby.c:27` `while (button_is_pressed()) {}`.
  Spins on `RTC.PITSTATUS` and `CLKCTRL.MCLKSTATUS` exit when the mock
  reads 0.
- The awake main loop (`fsm/main.c`) has no sleep unless `USE_IDLE_MODE`
  calls `idle_mode()` -> `sleep_cpu()`.

## Goals / Non-Goals

**Goals:**
- Answer each Go/No-Go criterion with evidence (build log, assert result,
  register dump), not with a judgment call.
- Keep the Anduril tree read-only; every needed source change is recorded
  as a finding, with the exact location, instead of applied.
- Make the virtual-time model concrete enough to judge for P1.

**Non-Goals:**
- Reusable code. Nothing here is the future `arch/host`; P1 rewrites it.
- Fidelity of time per main-loop iteration, analog behaviour, plant model.
- Any target other than `hank/emisar-d3aa`, any MCU other than avr32dd20.

## Decisions

### D1: Rewrite the device header instead of mapping low memory

A script copies `ioavr32dd20.h` into the spike build dir and replaces every
`(*(<T> *) 0xNNNN)` with `(*(<T> *)(fake_io + 0xNNNN))`; `_SFR_MEM8/16`
and friends in the host `sfr_defs.h` resolve to the same `fake_io` offsets.
`fake_io` is a `volatile uint8_t[0x10000]` (data space of the part fits
well below 64 KiB; flash-mapped ranges are not accessed as registers).

Alternatives: map a page at the register addresses with `mmap(MAP_FIXED)`
(blocked by `vm.mmap_min_addr`, needs root or `CAP_SYS_RAWIO`, not portable
to CI); compile as C++ with register classes (would intercept reads, but
Anduril relies on C-only constructs and gnu89 inline semantics); hand-written
register header (does not scale to four MCU families).

### D2: Prove the layout with generated asserts

The same script emits, for every SFR macro whose name matches a struct
member (`DAC0_DATA` -> `DAC0.DATA`, `PORTA_OUT` -> `PORTA.OUT`),
`_Static_assert(offsetof(<T>, <MEMBER>) == <addr> - <base>, ...)`.
Pairs it cannot match are listed, not guessed. A failing assert means x86
padding differs from the AVR layout; then the fallback is
`#pragma pack(1)` around the struct typedefs, re-checked by the same
asserts.

### D3: Virtual time advances only at explicit points

The harness owns a `uint64_t` sim time in CPU cycles at `F_CPU`
(12 MHz) and a queue of due interrupts (WDT every 16 ms per
`RTC.PITCTRLA`, ADC result after a fixed conversion time when
`ADC0.COMMAND` started one, PCINT on a scripted button edge if
`PORTA.PIN4CTRL` has ISC set).

Time moves at:
- `_delay_loop_2(n)`: `4 * n` cycles, scaled by the prescaler currently
  in `CLKCTRL.MCLKCTRLB` (so `USE_DYNAMIC_UNDERCLOCKING` is honoured).
- `sleep_cpu()`: jump to the next due interrupt.
- Spin points (see D5): jump to the next due interrupt.
- Main-loop pass: jump to the next due interrupt ("one pass per event").

At each point the harness runs every due ISR (`__vector_N`), in vector
order, before returning. ISRs never run in the middle of firmware code,
which matches the SiL model in `docs/initial-idea.md`.

Alternative: a fixed cycle charge per main-loop pass (closer to real
hardware, but thousands of passes per tick and an arbitrary constant).
The spike records whether any `loop()` path depends on the pass count.

### D4: `ISR(v)` maps to `__vector_N`, as in avr-libc

Host `interrupt.h` defines `ISR(v)` via one level of indirection so that
`WDT_vect` -> `RTC_PIT_vect` -> `_VECTOR(n)` expands, and `_VECTOR(n)` to
`__vector_##n`. The harness declares the three vectors it delivers by
number, taken from the device header, so a wrong mapping fails at link
time.

### D5: Hooks without touching Anduril, where possible

- Main loop and the two spin-waits have no natural call to intercept.
  Approach in order of preference, decided per site during the spike:
  1. Preprocessor: `button_is_pressed()` cannot be redefined (it is
     defined in `fsm/pcint.c`), but its only register read is
     `SWITCH_PORT` (`fsm/pcint.c:11`, read-only). The hwdef guards the
     switch block with `#ifndef SWITCH_PIN`, so the spike can predefine
     the whole block (`SWITCH_PIN`, `SWITCH_PORT`, `SWITCH_ISC_REG`,
     `SWITCH_VECT`, `SWITCH_INTFLG`) with `SWITCH_PORT` as a call
     `host_read_switch()` that advances time to the next event before
     returning the pin state. This covers the `standby.c` spin.
  2. A read hook in the mock: the same pattern for any other register a
     spin reads.
  3. If neither works (`while (! irq_adc) {}` reads a plain volatile
     global), the spike applies a local patch on a scratch copy of the
     source, never in `~/anduril`, and records the site as a required fork
     hook (`HOST_SPIN()`; `HOST_IDLE()` in the main loop).
- `main()` stays as is; the harness is linked as the program and calls a
  renamed entry (`-Dmain=anduril_main`).
- `reboot()` and `while (1) {}` after a reset request end the run with a
  distinct exit status; restarting is out of scope for the spike.

### D6: Stubs

`cli/sei` are no-ops that track a flag (ISR delivery is skipped while
cleared); `_PROTECTED_WRITE(reg, v)` is `reg = v`; `wdt_*`, `sleep_enable`,
`sleep_disable`, `set_sleep_mode` record state in harness variables;
`eeprom_read_byte` / `eeprom_update_byte` use a 256-byte array dumped at
exit (file persistence comes in P1); `PROGMEM` is empty and `pgm_read_*`
are plain reads; `FUSES = {...}` compiles to an unused static struct.
`SIGROW.TEMPSENSE0/1` get plausible values in `fake_io` before boot,
so temperature readings are sane.

### D7: Harness scenario

One hard-coded scenario, printed as a register trace on every change of
`DAC0.DATA`, `VREF.DAC0REF`, `PORTA.OUT`, `PORTD.OUT`, the aux pins and
the sleep state:

1. Power on with the switch released, a battery voltage on the AIN25
   result that reads as ~3.7 V via `mcu_vdivider_raw2cooked`.
2. Boot through the weak-battery test and its blink.
3. Expect standby (`sleep_cpu` with power-down).
4. Click (press 100 ms, release) -> expect the default level
   (`DEFAULT_LEVEL 50`: HDR on, BST enable high, DAC data nonzero).
5. Click -> expect off and standby again.

## Risks / Trade-offs

- [Header rewrite misses a register form] -> the build fails on access to a
  literal low address only at run time (segfault); the script reports
  every `0xNNNN` it did not rewrite, and the harness runs under
  `-fsanitize=address,undefined`.
- [Padding differs on x86] -> D2 asserts catch it at compile time;
  `#pragma pack(1)` fallback.
- [`int` width hides AVR overflows] -> accepted for the spike; noted as a
  P1/AVR-leg risk, not measured here.
- [Time model "one pass per event" changes behaviour] -> the scenario is
  checked against the documented D3AA behaviour (boot blink, default
  level, off); deviations go into FINDINGS.md with the responsible
  `loop()` path.
- [Weak-battery test reads ADC in a tight spin] -> needs the ADC model
  in D3 to complete conversions on time, or the boot hangs; a hang with a
  timeout in the harness is itself a finding.

## Open Questions

- Exact ADC conversion time to model (datasheet value vs a fixed tick
  fraction); any value that completes before the next WDT tick is enough
  for the spike.
- Whether `-fwhole-program` should stay in the host build; it is harmless
  for one TU but may hide symbols the harness needs (`-Dmain=` plus
  `__attribute__((used))` if so).
