
# Initial idea: SiL test bench for Anduril firmware

> Captured 2026-12-17 in a discussion about flashlight drivers, before this repo
> existed. It is the starting point for discussion, not a decided design. It
> follows the pattern of `esphome-sil` (see its `docs/initial-idea.md`) and
> reuses as much of that code as fits.

## Why This Matters

Driver hardware is largely solved: boost drivers such as the D3AA (thefreeman)
and Lume X1 (loneoceans) run at 93-94 % efficiency, constant current, with
high dynamic range. What still breaks is the **firmware**, and the ChangeLog
shows how it breaks:

| Kind | Examples from `anduril/ChangeLog.md` | SiL? |
|---|---|---|
| Feature interaction | "3C in Tactical Mode would change the channel", "Tactical Mode clobbers strobe group memory", "Wrong channel after colored factory reset", "auto-lock didn't work quite right when Smooth POVD was …", "`2C` return-from-turbo didn't work while using a weak …", "RGB aux turning on during momentary mode" | yes |
| Per-target config | "reversed warm and cool channels" (blf-lt1-t1616), "incorrect e-switch pin assignments", "too-high default ceiling" (ts10), "missing item in globals menu on some lights", "'v' shaped ramp at low levels" | yes |
| Refactor regressions | "Broke thermal regulation (oops)" (noctigon-kr4), "Broke sleep voltage measurement on attiny1616 (oops)", fw3x-lume1 battery measurement | yes (logic) |
| Sleep / ADC | "spurious low-voltage warnings while asleep", "oscillating aux voltage" | partly |
| Analog / physics | moon flicker on boost, Smooth POVD flicker, blurry party strobe, delay timing | no (HiL) |

Roughly two thirds are logic, combination or per-target bugs. None of them is
"the menu does not work"; they are **combinations** and **one target out of
~70** that nobody tests by hand, because nobody owns all the lights.

Goal: a local, deterministic, closed-loop bench that runs the real Anduril
sources (`fsm/`, `ui/anduril/`, the real `hw/*/hwdef.c`) on Linux against a
plant model (battery, thermals, driver transfer function), usable by
developers, agents and GitHub Actions, with a live web UI.

Test pyramid: host SiL (this repo) -> AVR SiL (same tests, avr-gcc + simavr)
-> minimal HiL (one logic-only board per MCU family) -> real light.

## Scope Estimate

**Large**: a full milestone. A large share of the infrastructure comes from
`esphome-sil`, so it is smaller than that project was.

## What the Actions Actually Test

A "menu works" test is close to worthless. The value is in tests nobody has to
write by hand, in this priority order:

1. **Golden trace diff per target.** A fixed set of click sequences runs on
   every target; the output traces are checked in. A PR shows "behaviour
   changed on 12 targets" with the diff. A refactor expects zero diff. This is
   the behavioural counterpart of the size baseline, and it would have caught
   every "(oops)" above.
2. **Generated invariants across all targets.** Level 0 means all outputs
   off. LED current rises monotonically over the ramp (catches V shapes,
   bumps, swapped channels). Default ceiling and Simple UI stay under a safe
   limit. In sleep: ADC and DAC off, boost enable low, the right sleep mode,
   pull-ups as intended (standby current as a logic test). Factory reset
   restores defaults. Every menu is reachable.
3. **Fuzzing.** Random clicks, holds, voltage sags, temperature steps, with
   invariants checked all along: never stuck (from any state, idle plus a
   click sequence reaches OFF); no output in lockout except momentary moon;
   off after LVP; stored state (strobe memory, channel) stays consistent.
4. **Closed loops against the model.** Thermal regulation against a lumped
   thermal model (no oscillation, settles). LVP against the battery model
   (steps down cleanly, no flapping). "2C with a weak battery" as a regression
   test.

### Canary bug: aux voltage colour chatters at a threshold

A known, still open bug to prove the fuzzer works before it is trusted:
when the battery voltage sits between two thresholds of `voltage_colors[]`,
the aux voltage colour (POVD, aux "voltage" mode) flips back and forth.

- Cause (`ui/anduril/aux-leds.c`, `voltage_to_rgb()`): the colour is a pure
  function of the current `voltage` (8 bit, 0.02 V steps), with no
  hysteresis. The lowpass in `fsm/adc.c` reduces noise but cannot stop a
  value that sits on a threshold from crossing it.
- Known upstream: "Partially fixed oscillating aux LED voltage colors while
  off. Better than before, but can still happen in some cases" (attiny1616,
  attiny1634) and "Fixed oscillating RGB aux colors while asleep in voltage
  mode, mostly" (2023-04-25).
- Possible second mechanism (hypothesis, to check in the model): the aux load
  depends on the colour (one LED vs two vs three) and on the 3 s high phase
  after off, so `R_int · I_aux` shifts the measured voltage with the colour
  and can turn noise into a limit cycle on a weak cell.
- Click fuzzing does not find it. It needs **environment fuzzing**: hold the
  true voltage at each threshold ± a few mV, with ADC noise and internal
  resistance in the plant, in standby (1 s measurements, the
  `USE_LOWPASS_WHILE_ASLEEP` variants) and in POVD, with and without
  `USE_SMOOTH_POVD`, on attiny1616, attiny1634 and avr32dd20 targets.
- Invariants:
  - **No chatter:** with a constant true voltage, the discrete colour
    changes at most once per window (e.g. 60 s of sim time).
  - **Monotonic on discharge:** during a slow discharge the colour never
    returns to a higher-voltage colour.
  - Smooth POVD: the colour change per second stays bounded.
- Acceptance for the fuzzer phase: it finds this bug unprompted, within a
  fixed budget, and shrinks it to a minimal case (threshold, noise,
  target). After the fix (hysteresis on the colour index, e.g. leave a
  colour only after crossing its threshold by 1-2 steps) the same run passes
  and stays as a regression test.

Not covered: how flicker, the ramp or the tint feel; per-host thermal tuning;
hardware errata. That stays with HiL and the real light.

## Design (from the discussion)

### Three processes, as in esphome-sil

1. **Firmware:** a host build of the real Anduril sources for one target
   (`hw/<brand>/<model>/anduril.h`). A new arch backend `arch/host.{c,h}`
   replaces the AVR one. A small sim-bus client in C connects it to the
   simulator.
2. **Simulator:** `asil` (Go), the plant model and the bench. Mostly lifted
   from `esphome-sil`.
3. **Test automation:** the CLI (one JSON value per command), pytest via uv
   for scenarios, Go e2e tests for the bench itself.

### Register mock instead of a rewritten HAL

- avr-libc reaches registers through `_SFR_MEM8(addr)` and friends.
  Redirect these to a global `fake_io[]` array, and the real
  `hwdef.c` code (`set_level_*`, PWM, DAC, Vref, HDR pins) compiles on x86
  unchanged. The simulator reads the resulting register values.
- Stub `PROGMEM` / `pgm_read_*`, `ISR()`, `sleep_*`, `wdt_*`, `cli()`/`sei()`
  and EEPROM access (backed by a file per instance).
- Keep the build flags that change semantics: single translation unit
  (`ui/anduril/anduril.c`), `-std=gnu99 -fgnu89-inline -fshort-enums`,
  `-DCFG_H=<target>` (see `bin/build.sh`).
- The MCU families (attiny85, attiny1634, attiny1616, avr32dd20) each need
  their register set in the mock. Start with avr32dd20 (D3AA, Lume X1), then
  attiny1616.

### Lockstep time, not a time factor

`esphome-sil` runs on wall time with a time factor and pays for it in flaky
timing tests ("timing failures treated as flakes"). Anduril has no OS loop:
its only time base is the WDT tick (`fsm/wdt.c`: `ISR(WDT_vect)` sets
`irq_wdt`, the main loop handles it, ~16 ms per tick). So:

- The simulator sends `tick`; the firmware sets `irq_wdt`, runs the main loop
  until idle, reports its outputs and answers `done`.
- The tricky part: the UI blocks inside `nice_delay_ms()` and `delay_4ms()`
  (`fsm/events.h`; 36 calls to `nice_delay_ms` in `ui/anduril/` alone, e.g.
  for blinks). In the host build these hand control back to the simulator,
  which advances virtual time and delivers pending button events, exactly as
  the real WDT would during the delay. This has to be in the design from day
  one.
- Result: deterministic and as fast as the CPU allows. A full battery
  discharge takes seconds in CI; the web UI runs the same thing at x1.
- `internal/clock/manual.go` from esphome-sil is the starting point on the Go
  side.

### Plant model

- **Battery:** open-circuit voltage over state of charge, internal
  resistance, capacity, coulomb counting. Presets for 14500, 18650, 21700,
  26650, NiMH AA, weak/alkaline AA. Gives sag under load, LVP and runtime.
- **Thermals:** lumped `C·dT/dt = P − k·(T − T_amb)`, P from LED current and
  an efficiency figure. Turns thermal regulation into a real closed-loop test,
  the same way the fan PI loop is one in esphome-sil.
- **Driver transfer function per target:** register state to LED current per
  channel. Examples: FET + 7135 PWM (`emisar-d4s`: 3x7135 + FET), PWM + DSM
  into an opamp (old Hank boost on attiny1634, `noctigon-dm11/boost`), DAC +
  Vref + HDR range pins (`emisar-d3aa`, `lume-x1`). This is the only place
  where driver topology lives, as a **driver library `drivers/*.toml`**,
  analogous to `fans/*.toml`.
- **Power:** tailcap on/off with ms timing (battery detection at power-on,
  factory reset, power loss). Contact bounce stays with HiL.

### Sim-bus

- Keep the esphome-sil wire format: one flat JSON object per line, golden
  vectors read by both codecs (`protocol/PROTOCOL.md`). Port the header-only
  `sim_protocol.h` to C, or link it as a C++ object.
- Channels, first cut:
  - **in:** `button` (level), `vbat`, `temp`, `power`
  - **out:** the raw register outputs of the target (PWM compare values,
    DAC data, Vref, HDR and enable pins), `aux.rgb`, `button_led`
  - **debug out:** `state` (name of the current state function via a table
    built at compile time), `level`, `channel_mode`, EEPROM image on change
  - **lockstep:** `tick` / `done`

### What comes from esphome-sil

| Take over, mostly as is | Adapt | New |
|---|---|---|
| CLI contract (`internal/cli`, `apperr`; JSON on stdout, exit 0/1/2, `-i NAME`) | sim-bus channels and the C client | `arch/host` + register mock (in the Anduril tree) |
| Instance, lifecycle, supervisor | `fwbuild`: gcc for host, avr-gcc for AVR SiL instead of the ESPHome image; cache stays | plant: battery, thermals, driver transfer function |
| events, `watch`, `history` (NDJSON) | `replay`: command timeline through the plant | driver library `drivers/*.toml` |
| `internal/web` (guard, listener, WebSocket, reconnect, assets in the binary) | | the web page itself |
| `internal/clock` (Manual clock) | | golden traces, invariants, fuzzer |
| `uitest` + `cdptest` (headless Chrome), `e2e` harness, Python contract tests (uv) | | |

### Web UI

Same rules as esphome-sil: a pure client of the HTTP/WebSocket API, nothing
it can do that the CLI cannot, no CDN, assets inside the binary.

- The light: main LED glow (log scale over LED current), aux RGB, button LED.
- A hold-to-press button with ms timing (the USR hold logic exists).
- Sliders for battery voltage and temperature, a battery preset picker,
  tailcap on/off.
- Scope: level, LED current, temperature, battery voltage over time.
- Debug: current state name, ramp level, channel mode, EEPROM as a hex view
  in the layout of the existing EEPROM editor (Thomas A. and Kotarak).
- **Trace viewer mode:** load an NDJSON artifact from CI and step through a
  failing run in the same view.
- Later, optional: compile the host build to WASM (Emscripten) so the whole
  bench runs in the browser on GitHub Pages, as an interactive manual next to
  `anduril-webflasher`.

### GitHub Actions

Today `anduril` has `compile.yml` only (ubuntu-26.04, avr-gcc, DFP cache,
builds every hex).

1. **`sil` job:** host build per target (matrix), all scenarios headless in
   lockstep: golden diff, invariants, a time-boxed fuzz run with a fixed seed
   per PR plus a longer random-seed run nightly. GitHub-hosted runners are
   enough: no hardware, no Docker, no secrets (unlike the isolated
   self-hosted runner planned for wifi-fancontroller).
2. **Artifacts:** JUnit/JSON verdict, NDJSON traces, an HTML report; the job
   summary lists the targets whose behaviour changed. Failing runs open in
   the trace viewer.
3. **Later `sil-avr`:** the same scenarios as an avr-gcc build in simavr
   (see below).

## Repo Split (proposal)

| Repo | Contents |
|---|---|
| `anduril` (fork; upstream `ToyKeeper/anduril`) | `arch/host`, register mock, sim-bus C client, the `nice_delay_ms`/`delay_4ms` hooks. Small and upstream-friendly; no Go, no UI |
| `anduril-sil` (this) | simulator `asil`, plant, driver library, web UI, CLI, golden traces, invariants, fuzzer; pins an Anduril commit or tag |

The consumer interface (semver, as in esphome-sil): the host arch contract
(what `arch/host` expects from a target), the scenario format, the JSON result
of `asil run`, time semantics (all timestamps in sim time, tick = WDT tick).

## Pitfalls to Design For

- **`int` width:** 16 bit on AVR, 32 bit on x86. `uint8_t * uint8_t` and
  intermediate `uint16_t` math overflow on the AVR but not on the host;
  exactly the ramp, voltage and temperature math is at risk. Mitigation: the
  AVR SiL leg (the same logic plus register mock, built with avr-gcc for a large
  ATmega that simavr supports, e.g. atmega1284). A difference between host and
  AVR results is a portability bug. Whether simavr handles that part cleanly is
  unverified.
- **Struct layout and padding:** relevant for the EEPROM layout; covered by
  the same AVR leg and `-fshort-enums` on both.
- **Interrupt races:** in SiL an ISR only runs between ticks, never in the
  middle of a 16-bit store. Stays with HiL.
- **Flash, RAM, stack:** build-time checks (size baseline, `-fstack-usage`),
  not SiL.
- **Back-feeding** does not exist in SiL, but the HiL differential tests must
  avoid it (open-drain button, high series resistors, no pull-ups to the rig's
  VCC).

## HiL (later, small)

HiL no longer tests the firmware; it checks that the SiL model is right.

- One logic-only board per MCU family (same pins, no power stage; the
  existing test platform is one). An ESP32 or RP2040 as IO front end, the PC
  runs pytest and pymcuprog.
- Button via 2N7002 open-drain, a load switch for the tailcap, supply from a
  DAC + opamp buffer, a µA shunt (INA228 with a switched shunt, or a PPK2) for
  absolute standby current, UPDI for flashing and EEPROM read-back.
- **Differential testing:** a subset of the SiL scenarios runs on the board,
  and its pin trace is compared with the SiL trace. A few dozen scenarios per
  MCU family, nightly.
- Out of scope until needed: real power stage, RD6006, dummy LED load, LED
  current via INA226 (driver topology, not firmware).

## Phase Sketch

| Phase | Content |
|---|---|
| P1 | `arch/host` + register mock for avr32dd20, lockstep with the `nice_delay_ms` hooks, sim-bus C client, `asil` skeleton from esphome-sil, CLI `up/status/press/set/watch`; one target: `hank-emisar-d3aa` |
| P2 | Plant: battery presets, thermals, driver transfer function for D3AA / Lume X1 (DAC + HDR); closed-loop LVP and thermal tests |
| P3 | Invariants + CI on D3AA: fork rebased onto current upstream; seeded environment noise (vbat/ADC) in the model; invariants (aux colour chatter, OFF = outputs off, sleep = ADC/DAC/boost off, never stuck); a golden set for D3AA; battery divider per target instead of hard-wired; `sil` job in GitHub Actions with artifacts and job summary. Acceptance: replays the canary and upstream `4154e46` (post-off flash on D3AA-based lights) |
| P4 | attiny1616 representative `fireflies-lume-x1-attiny1616` (0461, FireflyLite Stellar X4: a real light for checks against hardware): attiny1616 register model, DAC with three UDR paths, passive RGB aux; same invariants and golden set. Acceptance: replays "broke sleep voltage measurement on attiny1616 (oops)" and the canary. Built in change `p4-attiny1616-lume-x1`; predictions for the real light in `docs/hardware-checks/x4-stellar.md` |
| P5 | attiny1634 representative `hank-emisar-d4k-3ch` (0151): the unmodified AVR firmware in simavr as a second backend instead of a register model of our own; linear PWM driver in the plant; goldens with a time tolerance. Acceptance: replays "noctigon-kr4: broke thermal regulation (oops)" (re-created on the D4K), the canary and a 16-bit overflow that the host build cannot show. Built in change `p5-simavr-attiny1634`; background in `docs/spikes/avr-emulator.md` |
| P6 | yasimavr as a second backend for the attiny1616: the unmodified X4 Stellar image (0461) next to its host build, with `asil compare` between the two; the host build charges the ADC interrupt. Acceptance: the sleep voltage replay and the 16-bit overflow on the X4's AVR image. Built in change `p6-yasimavr-attiny1616`; background in `docs/spikes/yasimavr-x4.md` |
| P7 | A chip description of the avr32dd20 for yasimavr: the D3AA's AVR image as a second backend. First independent check of the D3AA's ADC and interrupt times, which P6 took from the datasheet and the disassembly. Built in change `p7-yasimavr-avr32dd20` |
| P8 | The attiny1634 in yasimavr: the D4K's image in two emulators, compared with each other. Decided on 2026-12-27 with its numbers: both emulators stay, simavr is the D4K's default. Built in change `p8-yasimavr-attiny1634` |
| P8b | The attiny85 in yasimavr with the Emisar D4S (`hank-emisar-d4s`) as first light, no host build. After it, the question comes up again whether simavr stays |
| P9 | Breadth: every target of the three families in a build matrix, plant-free invariants everywhere, goldens everywhere, TWI/AW2016 mock, nightly upstream watchdog. Acceptance: the `button-led-per-state` diff |
| P10a | Emisar D4v2 with the FET+1 driver (`hank-emisar-d4v2`, 0113), the second attiny1634 light: battery by supply voltage, timer 1 with a changing period, FET in the plant. Built in change `p10-emisar-d4v2` |
| P10 | Fuzzer with invariants (clicks and environment: voltage, noise, temperature); nightly long runs; acceptance: finds the aux colour chatter canary unprompted |
| later | Web UI (light view, hold button, sliders, scope, state and EEPROM view, trace viewer); logic-only HiL board with differential tests; WASM build for the browser |

Revised 2026-12-25: P6 to P8 are new, breadth and fuzzer moved from P6 and
P7 to P9 and P10.

Revised 2026-12-18 after the aux colour chatter spike
(`spike/aux-voltage-chatter/FINDINGS.md`): the goal is upstream quality, so
breadth across MCU families comes before the web UI, with one representative
target per family first. Each phase must replay at least one real historical
bug. The original sketch had P3 = goldens across all avr32dd20 targets,
P4 = web UI, P5 = attiny1616/1634 and the full matrix, P6 = fuzzer.

First real use case: the `button-led-per-state` branch. The golden diff should
show that only the button LED changed, on every target that has one.

## Open Questions

- Whether ToyKeeper would accept `arch/host` upstream, or it stays in the fork.
- State name table: generate it from the sources at build time, or keep it by
  hand in the host arch.
- Golden traces: compact enough to review in a PR? Probably per-target NDJSON
  with change events only, plus a summary table.
- Where trace files live: in `anduril-sil` (keyed by Anduril commit) or in the
  fork.
- Which driver data exists for the transfer functions (Rsense, Vset dividers)
  beyond what `hwdef.h` comments state; some will need measuring.
- simavr support for a large ATmega (or another way to get 16-bit `int`
  semantics with avr-gcc).

## Breadcrumbs

- `anduril/bin/build.sh`: build flags, single translation unit, `CFG_H`.
- `anduril/arch/mcu.h`: avr-libc includes (`avr/io.h`, `avr/eeprom.h`,
  `avr/sleep.h`, `avr/wdt.h`) the host arch must stand in for.
- `anduril/arch/avr32dd20.{c,h}`, `attiny1616.{c,h}`, `attiny1634.{c,h}`,
  `attiny85.{c,h}`: per-MCU code to mirror.
- `anduril/fsm/wdt.c`: `ISR(WDT_vect)` / `irq_wdt`, the tick.
- `anduril/fsm/events.h`: `nice_delay_ms()`, `delay_4ms()`.
- `anduril/hw/hank/emisar-d3aa/hwdef.{h,c}`: DAC + Vref + HDR, voltage
  divider, button LED on PA7, aux RGB; P1 reference target.
- `anduril/hw/hank/lume-x1/`: same driver family, 40 W.
- `anduril/hw/hank/noctigon-dm11/boost/`: PWM + DSM into an opamp.
- `anduril/hw/hank/emisar-d4s/`: 3x7135 + FET.
- `anduril/.github/workflows/compile.yml`: the existing CI job.
- `anduril/openspec/changes/button-led-per-state/`: first use case, and its
  `sizes-baseline.txt`.
- `esphome-sil`: `protocol/PROTOCOL.md`, `components/sim_bus/sim_protocol.h`,
  `internal/{cli,apperr,instance,lifecycle,supervisor,events,web,clock,replay,fwbuild}`,
  `uitest/`, `internal/cdptest/`, `e2e/`, `tests/` (uv).
- BLF: "Emisar D3AA driver technical information" (thefreeman): driver
  numbers (2 A at 9 V on Li-ion, 0.6 A on NiMH, 5.5 A input limit, ~40/80 µA
  standby, ~1.6 mA MCU draw).
