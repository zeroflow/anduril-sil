## ADDED Requirements

### Requirement: Thermal regulation brings the temperature down

A scenario marked for this check SHALL name a temperature and a time. From
that time until the scenario's end or the light's turning off, the MCU
temperature SHALL be at most that temperature. A scenario in which the MCU
never gets hotter than that temperature SHALL fail the check as
inconclusive, because it tests nothing.

#### Scenario: Regulated light

- **GIVEN** the D4K on turbo with the plant, marked with a temperature and a time
- **WHEN** the check runs on the lock commit
- **THEN** the MCU temperature exceeds the named temperature before the named time, stays at or below it afterwards, and the check holds

#### Scenario: Step-down stops too high

- **GIVEN** a trace in which the MCU is still hotter than the named temperature after the named time
- **WHEN** the check runs
- **THEN** it reports a violation with the sim time, the temperature and the level

#### Scenario: Light never got hot

- **GIVEN** a trace in which the MCU temperature never exceeds the named temperature
- **WHEN** the check runs
- **THEN** it fails and says that the scenario is inconclusive

#### Scenario: No plant

- **WHEN** a marked scenario has no plant
- **THEN** the suite manifest is refused, naming the scenario

## MODIFIED Requirements

### Requirement: Level zero means no LED current

At every frame boundary (the state after the last change at a sim time)
where `dbg.level` is 0, the commanded LED current that the light model
computes from the register outputs SHALL be zero. A target's manifest MAY
give a settle time of at most 1 ms, for firmware whose code takes sim time.
A disagreement that lasts at most that long SHALL then be no violation.

#### Scenario: Off after a click

- **WHEN** the D3AA scenario turns the light on and off with clicks
- **THEN** at every frame boundary with `dbg.level` 0 the commanded LED current is zero, and the invariant holds

#### Scenario: Armed output at level zero

- **GIVEN** a trace in which the boost is enabled, the clamp released and the DAC code nonzero at a frame boundary where `dbg.level` is 0
- **WHEN** the invariant runs
- **THEN** it reports a violation at that sim time

#### Scenario: Writes a few microseconds apart

- **GIVEN** a target with a settle time of 200 us and a trace in which the LED outputs turn on 80 us before `dbg.level` changes
- **WHEN** the invariant runs
- **THEN** it holds, and without the settle time it reports a violation

### Requirement: Aux colour does not chatter

In a scenario marked for this check, which holds the true battery voltage
constant under ADC noise, the aux RGB colour that is shown SHALL change
at most once in any 60 s window. The window starts 60 s after the
scenario starts. Dark frames of a blink pattern SHALL be skipped, and with a settle time in
the target's manifest also colours that last at most that long.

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
Dark frames SHALL be skipped, and with a settle time in the target's
manifest also colours that last at most that long.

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
