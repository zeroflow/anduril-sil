# Design

## Context

See proposal.md for the motivation. The requirements are in the specs
`plant-model` and `plant-library`, and in the deltas to `asil-instance`
and `asil-sim-control`.

What exists after `p1-asil-skeleton`:

- The supervisor's driver goroutine (`internal/supervisor/driver.go`) owns
  the lockstep session. It grants sim time with `RunUntil`, applies queued
  inputs (button edges, `set`) at exact sim times between grants, emits
  `in`/`out` events into the broker, and keeps the latest value of every
  output channel for `status`. Real-time mode grants up to `maxGrant`
  (100 ms) per step, inside a 10 ms wall-clock tick.
- Inputs take effect at the last `done` and stay fixed for the whole grant
  (`sim-bus-lockstep`, "Inputs take effect at grant boundaries"). The
  firmware reports its output changes with exact sim times, but only at the
  end of a grant.
- `internal/scenario.Run` plays scenario files with its own grant loop;
  `asil run` calls it.
- The D3AA's driver constants are in the firmware tree:
  `hw/hank/emisar-d3aa/anduril.h` (HP Rsense 24.5 mΩ, LP Rsense 3.3 Ω, HDR
  ratio 131.5, ramp 0.02 mA to 2001 mA, gear tops 30/40/119/150) and
  `hwdef.h`/`hwdef.c` (DAC data left-aligned by 6 bits, Vref V10/V25, HDR
  on PD5, boost enable on PA6, IN- NFET on PD4, battery divider
  100/(330+100)).
- esphome-sil reads its fan library from TOML with
  `github.com/pelletier/go-toml/v2` and `DisallowUnknownFields`.

## Goals / Non-Goals

**Goals:**

- One plant implementation, used by the supervisor and the scenario
  driver alike, so that an instance and `asil run` give the same events
  for the same inputs.
- The plant is a pure function of its state, the output history of one
  tick and the tick length: no wall time, no I/O, no goroutines.
- New lights and cells are data. The code knows driver *kinds* (here:
  DAC with switched sense ranges), not lights.

**Non-Goals:**

- MCU brown-out and reset when the battery collapses. The MCU keeps
  running whatever `vbat` is; only the boost hiccups or stays off (D6).
- Current drawn by aux LEDs, the button LED and the MCU. Standby drain is
  zero in this change.
- Temperature dependence of battery and LED parameters.
- Plant parameters as `asil` flags beyond battery, state of charge and
  ambient. Other parameters change by editing the model files.

## Decisions

### D1 Plant tick of 10 ms of sim time, on absolute boundaries

The plant steps at sim times that are multiples of 10 ms. In plant mode,
every grant ends at the next boundary at the latest. Grants still end
earlier at queued input times (button edges keep their exact times), so a
tick may be made of several grants. At a boundary, in this order: the
firmware's output changes up to the boundary are already emitted; the plant
steps; the `plant.*` debug outputs are emitted; the new `vbat` and `temp`
are set on the session and emitted as `in` events. They take effect for the
next grant.

*Why fixed and not on every output change:* inputs cannot change inside a
grant (sim-bus contract), so the plant cannot react faster than the grant
length anyway. Stopping the firmware at each output change would need a
protocol change in the fork. 10 ms is far below the ADC averaging and the
step-down timing of Anduril. *Why absolute boundaries:* the tick grid then
does not depend on when commands arrive, which keeps manual runs
deterministic and makes the scenario driver and the supervisor agree.
*Cost:* 100 grants per sim second; the D3AA scenario of 20 s took about
0.1 s wall time with one grant per input change. The implementation measures the plant
mode; the budget is 10 min of sim time in under 60 s of wall time.

### D2 Piecewise integration inside a tick

The plant does not sample the outputs once per tick. It receives the
output changes of the tick with their sim times and integrates over the
segments between them: LED current, battery current, charge and heat are
held constant per segment. Battery voltage and temperatures are computed at
segment ends; only the values at the boundary go to the firmware.

*Why:* charge and heat then do not depend on where an output change falls
inside a tick, and a 60 ms click on a 10 ms grid is not over- or
under-counted. Cost is a handful of float operations per output change.

### D3 `internal/plant` as a pure package; models loaded separately

`internal/plant` holds the model types, the TOML loader and validation,
and a `Plant` value with `Step(segments, dt) -> (inputs, debug)`. The
supervisor driver and `internal/scenario` each own one `Plant` and call it
at tick boundaries. The plant never touches the session, the broker or the
clock.

*Alternative:* the plant as a separate goroutine or process feeding inputs
like a user. Rejected: it would need its own synchronisation with grants
and would make determinism depend on scheduling.

### D4 Model files in the repo, read at run time

Models live in `plant/lights/`, `plant/leds/` and `plant/batteries/` of the
anduril-sil checkout and are read at `up` (or `asil run`) from the repo
root that firmware resolution already finds (`ASIL_REPO`, cwd, executable).
The supervisor gets the resolved models through `spec.json`, so a running
instance does not change when a file is edited. Files are decoded with
`go-toml/v2` and `DisallowUnknownFields`, and carry `schema = 1`.

*Alternative:* embedding the files in the binary, as esphome-sil does with
its fans. Rejected for now: `asil` already needs the checkout to build
firmware, and adding a cell should not need a rebuild (spec "A cell model
is added without code").

### D5 Light model: driver kind `dac-ranges`

A light model names its target and a driver kind. The only kind in this
change is `dac-ranges`:

```toml
schema = 1
target = "hank/emisar-d3aa"
driver = "dac-ranges"
source = "hw/hank/emisar-d3aa/anduril.h comments; MP3432 datasheet"

[dac]
data   = "reg.dac0_data"      # sim-bus channel
shift  = 6                    # left-aligned 10-bit value
bits   = 10
vref   = "reg.vref_dac0ref"   # channel; code -> volts below
vref_v = { V10 = 1.024, V25 = 2.5 }
scale  = 0.0196               # sense volts per DAC volt, fitted to 2001 mA

[enable]                       # current is 0 unless all hold
boost  = { ch = "reg.porta_out", bit = 6, level = 1 }
in_nfet = { ch = "reg.portd_out", bit = 4, level = 0 }

[[ranges]]                     # first match wins; N ranges (Lume X1: 3)
when = { ch = "reg.portd_out", bit = 5, level = 1 }
rsense_ohm = 0.0245
[[ranges]]
rsense_ohm = 3.3

[boost]
efficiency = 0.85
i_in_max_a = ...               # MP3432 datasheet
vin_min_v = ...                # below: boost off (UVLO)

[led]
model = "nichia-519a"          # D9
series = 3

[thermal]
c_head_j_per_k = ...
c_driver_j_per_k = ...
k_head_driver_w_per_k = ...
k_driver_ambient_w_per_k = ...

[battery]
default = "li-ion-14500"
form_factors = ["AA", "14500"]
```

Channel names, register encodings and the value of `scale` are settled
during implementation against the sim-bus manifest and the ramp test. The format is
shown here to fix the shape, not the numbers. `scale` is one fitted
number checked by the ramp scenario of the spec, instead of the Vset
divider values that the firmware comments give only partly.

*Why ranges as a list with pin conditions:* the Lume X1 has three ranges
on three pins; it then needs only a new file.

### D6 Electrical solution per segment

Given the commanded LED current `I_cmd` from D5:

1. LED power `P_led = Vf(I_cmd) * series * I_cmd`; boost input power
   `P_in = P_led / efficiency`.
2. Battery: `E = OCV(soc) - V_rc`. A constant-power load on a source with
   internal resistance gives `I_bat = (E - sqrt(E^2 - 4 Ri P_in)) / (2 Ri)`.
   If there is no root (more power than the cell can deliver) or `I_bat`
   exceeds `i_in_max_a`, the battery current is `i_in_max_a`.
3. `Vbat = E - I_bat Ri`. If `Vbat < vin_min_v` (UVLO), the boost
   hiccups: it cuts out only after the cell has collapsed below the
   threshold, so on average it holds the cell at `vin_hiccup_v`
   (<= `vin_min_v`) and draws `I_bat = min(i_in_max_a, (E - vin_hiccup_v)
   / Ri)`; with `E <= vin_min_v` it does not start and draws nothing.
4. If the battery current was limited (step 2 or 3), the delivered LED
   power is `I_bat * Vbat * efficiency`, and the actual LED current is the
   current at which `Vf(I) * series * I` equals it (bisection on the
   monotonic LED table).

*Revised during implementation:* the first version turned the boost off
for the segment below UVLO and limited the current to the cell's
maximum-power point. With a weak cell the LED then went dark and the
firmware read the cell's unloaded voltage, so it never saw the sag that the
spec's "Sag on a weak cell triggers step-down" needs. A current-limited
boost does not track the maximum-power point; below UVLO it cycles and
holds its input near the threshold. The average sits below the threshold
(`vin_hiccup_v`), as decided with the user: with the average at exactly
0.7 V, Anduril's AA low-voltage test (`voltage < 0.7 V`, strict) never
fired.

*Why constant power and not constant current:* a boost converter draws
more current as the cell sags. This positive feedback is what makes weak
cells collapse, and it is the behaviour the spec's sag scenarios test.

### D7 Battery and thermal integration

- Battery: `soc -= I_bat * dt / capacity`, clamped at 0. The RC pair is
  discretised exactly: `V_rc = V_rc * exp(-dt/tau) + I_bat R1 (1 - exp(-dt/tau))`.
  OCV is piecewise linear in a table over state of charge. `Ri` is a
  scalar or a table over state of charge (alkaline cells need the table).
- Thermal: forward Euler on the two nodes, with `dt` the segment length.
  The loader rejects a model whose smallest time constant `C/k` is below
  0.1 s, so that a 10 ms step is stable.
- Initial state at `up`: `V_rc = 0`, both nodes at ambient, state of
  charge from `--soc`.

### D8 Rounding and event volume

Inputs to the firmware: `vbat` 1 mV, `temp` 0.1 C (spec). Debug channels:
`plant.i_led_cmd` and `plant.i_led` 0.01 mA (level 1 is 0.02 mA),
`plant.i_bat` 1 mA, `plant.vbat` 1 mV, `plant.lumens` 0.1 lm, `plant.soc`
0.0001, `plant.t_head` and `plant.t_driver` 0.1 C. Rounding is half away
from zero on the float64 value, and an event is sent only when the rounded
value changes. A light at a steady level then sends a few events per
second, not one per channel per tick.

### D9 Parameter sources

Each file has a `source` key; numbers that are estimates say so in a
comment.

- Driver: the firmware's `anduril.h` comments (Rsense, ramp end points).
- Boost: MP3432 datasheet (input current limit, UVLO); efficiency 0.85 as
  a flat estimate.
- LED: the D3AA is sold with several emitters; the default light model
  uses one 3-LED option with datasheet Vf(I) and flux(I) tables, with flux
  scaled so that the top level matches the maker's published output.
  Optical watts come from flux over a luminous efficacy of radiation for
  white LEDs (a per-LED parameter, about 300 lm/W).
- Thermal: heat capacities from the light's published weight and
  aluminium; conductances estimated so that the top level reaches the
  50 C ceiling within a few minutes from 25 C, as reviews of similar AA
  lights describe.
- Batteries: datasheets and published discharge tests for OCV curves,
  internal resistance, RC pair and capacity. Samsung 50S and Sony VTC6
  from their datasheets and published tests.

### D10 Plant in scenario files

`"plant": {"battery": ID, "soc": X, "ambient": C}` in a scenario selects
the light model of the run's target. The scenario driver then uses the
same tick grid and the same order of events at a boundary as D1. Initial
inputs and events may not name `vbat` or `temp` when a plant block exists
(`invalid_scenario`); they may change `ambient`. A scenario without the
block runs the existing code path unchanged, so existing traces stay
byte-identical.

### D11 CLI and control surface

- `up`: `--plant auto|on|none`, `--battery`, `--soc`, `--ambient`. The
  resolved plant (light id, battery id, state of charge, ambient) goes
  into `spec.json` and `run.json`, and `up` reports it.
- `status`: a `plant` object (spec "Plant state in status").
- `set`: `ambient` channel; `vbat`/`temp` refused with `wrong_mode` while
  a plant runs. Validation stays client-side for the ranges and
  server-side for the mode, as for `step`.
- New error codes, all exit 1: `no_light_model`, `unknown_model`,
  `battery_incompatible`, `invalid_model`.

## Risks / Trade-offs

- [The firmware does not behave as the spec's closed-loop scenarios
  expect, for example in its NiMH handling] → The plant is checked first
  by its own unit tests (ramp, sag, recovery, heating). If a closed-loop
  scenario then fails because of what Anduril does, the test documents the
  actual behaviour, the README lists it under "Known firmware behaviour" as
  P1 did, and the spec scenario is revised with the user before the change
  is archived.
- [Parameters are estimates] → Scenarios check directions and orders
  (falls, rises, below, higher), not values, except the ramp end points
  that come from the firmware itself.
- [Plant mode is slower: 100 grants per sim second] → Measured during implementation
  against the 60 s budget for 10 min of sim time. If the budget is missed,
  the first lever is fewer round trips (grant to the boundary directly
  when no input is queued), not a larger tick.
- [Default plant changes `up` for the D3AA (BREAKING)] → `--plant none`
  restores the old behaviour; the existing e2e tests that compare against
  fixed-input scenarios pass it explicitly; README says so.
- [No brown-out] → A collapsing cell makes the boost hiccup (UVLO) while the MCU
  keeps running. Real lights may reset instead; out of scope here and noted
  in the README.
- [Event volume in long runs] → Rounding and change-only events (D8);
  watch readers that fall behind get `lagged` lines as before.

## Migration Plan

Additive except for the default plant on `up` of targets with a light
model. Existing scenario files and `asil run` without a plant block are
unchanged. The e2e helpers start instances that compare against
scenario traces with `--plant none`. Rollback is reverting the change;
model files have no other consumers.

## Open Questions

- Whether the state of charge should survive `down`/`up` like the EEPROM.
  Not in this change; it would be an addition to the instance state file,
  not a change of the plant.
- Which emitter option is the default D3AA light model. Any of them
  satisfies the specs; it is picked by the data available when the model files are written.
