# Proposal

## Why

Since `p1-asil-skeleton` (archived 2026-12-18), an `asil` instance runs the
real D3AA firmware, but its battery voltage and temperature are fixed
numbers that someone sets by hand. Nothing in the bench reacts to what the
firmware does. A turbo does not sag the battery or heat the light, so
Anduril's low-voltage protection and thermal regulation are never tested in
closed loop. P2 in `docs/initial-idea.md` adds the plant that closes this
loop. The goal is qualitatively correct behaviour, not quantitative
prediction: register state gives an LED current, the current gives light,
heat and battery load, and the firmware sees the battery voltage and the
temperature that result.

## What Changes

- **Plant for `hank/emisar-d3aa`.** A plant in the supervisor turns the
  firmware's register outputs into an LED current at each plant tick
  (10 ms of sim time). It then computes battery current, battery voltage,
  state of charge, head and driver temperature, and feeds `vbat` and `temp`
  back to the firmware as ordinary input changes. No switching cycles are
  simulated: the driver and LED are quasi-static, and only battery
  relaxation, charge and temperature carry state.
  - Driver: current from DAC data, DAC reference and the HDR sense range,
    zero while the boost is disabled. The constants come from the
    firmware's own `hw/hank/emisar-d3aa/anduril.h` (sense resistors 24.5 mΩ
    and 3.3 Ω, ramp from 0.02 mA to 2001 mA). A boost with a fixed
    efficiency and an input current limit sits between battery and LED.
  - LED: forward voltage and luminous flux over current from datasheet
    tables. The heat is electrical power minus emitted light.
  - Battery: open-circuit voltage over state of charge, internal
    resistance, one RC pair for relaxation, and a capacity that is used up
    by coulomb counting.
  - Thermals: two lumped nodes. The head is heated by the LEDs. The driver
    board is heated by the boost loss and holds the MCU temperature sensor.
    Both lose heat to a settable ambient.
- **Debug outputs.** `plant.*` channels (LED current, commanded current,
  lumens, battery voltage and current, state of charge, head and driver
  temperature) appear as `out` events in `watch` and traces, and the plant
  state appears in `status`. The firmware never sees them.
- **Model library as data files.** Light, LED and battery models are TOML
  files in the repo (`plant/lights/`, `plant/leds/`, `plant/batteries/`).
  A new cell model such as a Samsung 50S or a Sony VTC6 is added with one
  file and no code change. Battery presets in this change are a generic
  Li-ion 14500, NiMH AA (Eneloop-type) and alkaline AA, plus Samsung 50S
  and Sony VTC6 data files. Those two are 21700 and 18650 cells, so the
  form-factor check refuses them on the D3AA; they show that the library
  takes real cell models.
- **Plant is switchable.** `asil up` runs the plant by default when the
  target has a light model. `--plant none` keeps the P1 behaviour, where
  `vbat` and `temp` are set by hand. With the plant, `up` takes
  `--battery`, `--soc` and `--ambient` instead of `--vbat` and `--temp`,
  and `asil set` takes `ambient` and refuses `vbat` and `temp`.
  **BREAKING**: `asil up` of a D3AA instance without flags now starts with
  the plant. Scripts that rely on fixed `vbat`/`temp` need `--plant none`.
- **Scenario files** take an optional `plant` block (battery, state of
  charge, ambient). Without it, `asil run` and the scenario driver behave
  exactly as now, and existing traces stay byte-identical.

Out of scope: the Lume X1 and other targets (the Lume X1 gets its own
change: three current ranges and battery sensing on VDD); quantitative
calibration against measurements; aux, button-LED and MCU standby current
in the battery budget; tailcap power cycling; keeping the state of charge
across `down`/`up`; the web UI (P4).

## Capabilities

### New Capabilities

- `plant-model`: the closed loop between firmware and plant: plant tick,
  driver and boost, LED, battery, thermals, the `plant.*` debug outputs,
  the plant in scenario files, and the qualitative D3AA behaviours the
  plant must produce (low-voltage step-down, NiMH without false alarm,
  sag on alkaline, thermal regulation).
- `plant-library`: the model files: their layout and validation, how a
  target finds its light model, how batteries are chosen by model id, the
  form-factor check, and adding a cell model without code changes.

### Modified Capabilities

- `asil-instance`: "Boot inputs" gains the plant mode (`--plant`,
  `--battery`, `--soc`, `--ambient`); "Status" gains the plant state.
- `asil-sim-control`: "Set inputs" refuses `vbat` and `temp` while the
  plant drives them, and gains the `ambient` channel.

## Impact

- **anduril-sil code**: new `internal/plant` (models, integration, file
  loading); the supervisor driver limits grants to the plant tick while a
  plant runs and applies plant inputs at grant boundaries; `internal/scenario`
  reads the optional `plant` block; `internal/control` gains the plant
  fields and the `ambient` channel; the CLI gains the `up` flags.
- **Data**: new `plant/` directory with TOML model files and the source of
  each parameter (firmware comment, datasheet or review) noted in the file.
- **Dependencies**: a TOML parser (`github.com/BurntSushi/toml` or
  `github.com/pelletier/go-toml/v2`, chosen in design).
- **Fork**: no change. The firmware already reads `vbat` and `temp` through
  its ADC model.
- **Tests**: existing e2e tests that need fixed inputs run with
  `--plant none`; new unit tests for each model and e2e tests for the
  closed-loop behaviours.
- **Consumers**: P3 golden traces can include plant scenarios; the P4 web
  UI shows `plant.lumens` and the temperatures.
