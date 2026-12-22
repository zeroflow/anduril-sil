# Spec Delta

## MODIFIED Requirements

### Requirement: Output channel set

The output channels SHALL be the target's register outputs
(`reg.<register>`, covering pin direction and level, pin control, PWM, DAC,
voltage reference, clock prescaler and ADC control), `sleep` (0 awake,
1 idle, 2 standby, 3 power-down) and the debug channels `dbg.state` and
`dbg.level`. The `chan` manifest SHALL list each one.

#### Scenario: Main LED on after a click

- **WHEN** the D3AA scenario clicks the button from standby
- **THEN** the trace contains `out` changes for the DAC data register (nonzero), the HDR pin (PD5 high) and the boost enable pin (PA6 high), each with its sim time

#### Scenario: Aux colour

- **WHEN** the D3AA firmware shows an aux colour in its post-off voltage display
- **THEN** the output changes of the red, green and blue aux channels (port pins, or the PWM compare registers on a target that draws the display as PWM, such as the D3AA) match the colour the firmware selected, in write order

## ADDED Requirements

### Requirement: Debug channels

`dbg.state` SHALL carry the name of the UI's current state function as a
string, from a table generated at build time without changes to UI
sources. `dbg.level` SHALL carry the current ramp level, 0 when off. Each
SHALL be reported at the time point at which its value changes.

#### Scenario: State and level after a click

- **WHEN** the D3AA scenario clicks the button once from off
- **THEN** the trace shows `dbg.level` changing from 0 as the light turns on (within the level-setting delays of `set_level()`), reaching the memorized level, and `dbg.state` changing from `off_state` to `steady_state` once the click is complete

#### Scenario: Unnamed state

- **WHEN** the current state function is not in the build's state name table
- **THEN** `dbg.state` reports `unknown` and the run continues


### Requirement: Scenario environment block

A scenario file SHALL accept an optional `env` object with
`adc_noise_lsb` (sigma in ADC steps, at least 0) and `seed` (a
non-negative integer). With it, the scenario driver and `asil run` SHALL
start the firmware with that noise and seed. Without it, runs SHALL be as
before this change.

#### Scenario: Noisy scenario

- **WHEN** a scenario with `env: {adc_noise_lsb: 2, seed: 1}` runs twice
- **THEN** both traces are byte-identical, and they differ from the trace of the same scenario without `env`

#### Scenario: Invalid env

- **WHEN** a scenario has a negative `adc_noise_lsb`, a negative or fractional `seed`, or an unknown key in `env`
- **THEN** it fails validation with `invalid_scenario` and no firmware is started
