# Proposal

## Why

The whole SiL bench (`docs/initial-idea.md`) rests on one assumption: the real
Anduril sources (`fsm/`, `ui/anduril/`, the real `hw/*/hwdef.c`) compile and
run on x86 Linux against a register mock, with deterministic virtual time.
The feasibility review found that assumption plausible but with two
corrections to the initial idea: redirecting `_SFR_MEM8` is not enough for the
avr32dd20 / attiny1616 family (its device headers address peripherals as
struct casts on fixed addresses), and the awake main loop never idles, so
"run until idle" needs explicit yield points. Before P1 is planned, a
time-boxed spike should turn these findings into a Go/No-Go answer.

## What Changes

- A throwaway spike under `spike/host-build/` in this repo that builds
  `hank/emisar-d3aa` (avr32dd20) from an unmodified Anduril checkout
  (`~/anduril`) with host gcc.
- A build-time rewrite of the DFP device header `ioavr32dd20.h` so every
  peripheral access lands in a `fake_io[]` array, plus generated
  `offsetof` asserts that prove struct and SFR forms hit the same bytes.
- Host stand-ins for the avr-libc headers Anduril uses (`avr/io.h`,
  `avr/interrupt.h`, `avr/sleep.h`, `avr/wdt.h`, `avr/eeprom.h`,
  `avr/pgmspace.h`, `avr/power.h`, `util/delay_basic.h`, `xmega` protected
  writes).
- A minimal C harness (no sim-bus, no Go) that runs `main()`, advances
  virtual time in `_delay_loop_2` and `sleep_cpu`, delivers WDT / ADC /
  PCINT interrupts, presses the button via the mock pin and dumps the
  output registers.
- A findings report (`spike/host-build/FINDINGS.md`): Go/No-Go per
  criterion, the exact list of hooks the Anduril fork needs, and surprises.

Out of scope: sim-bus, lockstep protocol, `asil`, plant model, other MCU
families, other targets, CI, any change to the Anduril tree.

## Capabilities

### New Capabilities

None. The spike produces evidence and a report, not durable behaviour; the
capabilities (host arch contract, lockstep time, register mock) get specified
in P1, informed by the spike result. This change sets `skip_specs: true`.

### Modified Capabilities

None.

## Impact

- New directory `spike/host-build/` in `anduril-sil`; disposable after P1
  planning.
- Reads `~/anduril` (pinned to the checked-out commit, currently `71fe301`)
  and its DFP pack under `arch/dfp/avrdd/`; writes nothing there.
- Needs only host `gcc` and `make`/shell; no avr-gcc, no simavr.
- Outcome feeds the P1 design: header strategy, hook list for the fork,
  and whether "one main-loop pass per event" is an acceptable time model.
