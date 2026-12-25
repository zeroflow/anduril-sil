# sil-invariants Specification

## Purpose

Rules that every firmware trace of the suite must satisfy, checked
automatically, so that behaviour bugs show up without a hand-written test
per case.

## Requirements

### Requirement: Invariants read the trace and the light model

An invariant SHALL be decided from a run's trace and the target's light
model alone, without re-running the firmware. A violation SHALL name the
invariant, the scenario, the sim time of the first offending event and
the channel values that break the rule.

#### Scenario: Violation report

- **WHEN** an invariant is violated in a scenario
- **THEN** the report names the invariant, the scenario, the sim time of the first violation and the values involved

#### Scenario: Same trace, same verdict

- **WHEN** the invariants run twice on the same trace
- **THEN** the verdicts are identical

### Requirement: Level zero means no LED current

At every frame boundary (the state after the last change at a sim time)
where `dbg.level` is 0, the commanded LED current that the light model
computes from the register outputs SHALL be zero.

#### Scenario: Off after a click

- **WHEN** the D3AA scenario turns the light on and off with clicks
- **THEN** at every frame boundary with `dbg.level` 0 the commanded LED current is zero, and the invariant holds

#### Scenario: Armed output at level zero

- **GIVEN** a trace in which the boost is enabled, the clamp released and the DAC code nonzero at a frame boundary where `dbg.level` is 0
- **WHEN** the invariant runs
- **THEN** it reports a violation at that sim time

### Requirement: Sleep means outputs off

While `sleep` is standby (2) or power-down (3), the light model's boost
enable pin (when it declares one) SHALL be at its inactive level and the
commanded LED current SHALL be zero. Other enable pins are not checked:
the D3AA's IN- NFET is released (its enabling level) whenever the light
is idle.

#### Scenario: Lockout standby

- **WHEN** the D3AA scenario enters lockout and the firmware sleeps in standby
- **THEN** the boost enable pin is low during every standby interval and the invariant holds

### Requirement: Power-off keeps the output clamped

When the light model declares an output clamp, every change of the boost
enable from active to inactive SHALL happen, in write order, while the
clamp pin is at its clamping level.

#### Scenario: Current upstream D3AA

- **WHEN** the D3AA firmware at the lock commit turns the main LED off
- **THEN** the IN- NFET clamp (PD4) is high when the boost enable (PA6) goes low, and the invariant holds

#### Scenario: Before upstream 4154e46

- **WHEN** the D3AA firmware with upstream `4154e46` reverted turns the main LED off
- **THEN** the boost enable goes low after the clamp was released, and the invariant reports a violation

### Requirement: Never stuck

After every suite scenario, the suite SHALL append the target's escape
sequence: release, wait, then per-state escape actions from the suite
manifest. `dbg.state` SHALL reach `off_state` within 30 s of sim time
after the scenario's end.

#### Scenario: Escape from lockout

- **GIVEN** a scenario that ends in `lockout_state`
- **WHEN** the escape sequence runs
- **THEN** `dbg.state` reaches `off_state` within 30 s and the invariant holds

#### Scenario: Stuck state

- **GIVEN** an escape sequence that cannot leave a state
- **WHEN** the scenario ends in that state
- **THEN** the invariant reports a violation naming the state the firmware stayed in

### Requirement: Aux colour does not chatter

In a scenario marked for this check, which holds the true battery voltage
constant under ADC noise, the aux RGB colour that is shown SHALL change
at most once in any 60 s window. The window starts 60 s after the
scenario starts. Dark frames of a blink pattern SHALL be skipped.

#### Scenario: Lock commit near the green/cyan threshold

- **GIVEN** the D3AA in lockout (aux blinking in voltage colour), the true voltage held at the green/cyan switching point, and ADC noise of 2 ADC steps
- **WHEN** the check runs on the lock commit firmware
- **THEN** it reports more than one colour change in a 60 s window

#### Scenario: With the hysteresis fix

- **WHEN** the same scenario runs on the lock commit with the hysteresis fix applied
- **THEN** the colour changes at most once per 60 s window and the check holds

### Requirement: Sleep voltage is measured

In a scenario marked for this check, the light sleeps with its aux LEDs in
voltage colour, and every scripted battery voltage step crosses a colour
threshold. After each step, the shown aux colour SHALL change within 10 s.
Dark frames SHALL be skipped.

#### Scenario: Colour follows the voltage

- **GIVEN** the 0461 in lockout standby at 4.0 V
- **WHEN** the battery voltage steps to 3.6 V and later to 3.2 V
- **THEN** the shown colour changes within 10 s of each step and the check holds

#### Scenario: Measurement stalled

- **GIVEN** a trace in which the shown colour stays the same for more than 10 s after a step
- **WHEN** the check runs
- **THEN** it reports a violation naming the step's sim time, the voltage and the colour that stayed

#### Scenario: No aux pins declared

- **WHEN** the target's light model declares no aux RGB pins
- **THEN** the check reports `not_applicable`
