# golden-traces Specification

## Purpose

Checked-in reference traces per target, cut down to behaviour a reviewer
can read, so that any change of firmware behaviour shows up as a diff and
a refactor can prove it changed nothing.

## Requirements

### Requirement: Golden projection

A golden SHALL be the projection of a scenario's trace. It SHALL keep
input changes, `dbg.*` and the register outputs that the projection does
not exclude. It SHALL drop the clock prescaler, `sleep`, ADC, ADC
reference and measured value (`dbg.voltage`, `dbg.temperature`) channels. It SHALL keep one line per channel per sim time, with
the value at that sim time's frame boundary.

#### Scenario: Clock churn removed

- **WHEN** the D3AA ramp scenario is projected
- **THEN** the golden holds no `reg.clkctrl_*`, `sleep` or `reg.adc0_*` line and holds the `reg.dac0_data` changes

#### Scenario: Clock churn removed on the attiny1634

- **WHEN** the D4K ramp scenario is projected
- **THEN** the golden holds no clock prescaler or ADC register line and holds the `pwm.main2` changes

#### Scenario: Frame collapse

- **GIVEN** a trace in which a channel changes three times at one sim time
- **WHEN** it is projected
- **THEN** the golden holds one line for that channel at that sim time, with the last value

### Requirement: Golden comparison

The suite SHALL compare the projection of each golden scenario with its
checked-in golden, byte for byte, unless the target's manifest gives a time
tolerance. On a mismatch it SHALL report the scenario, the number of
differing lines, the channels that differ, and the first differing lines of
both sides.

#### Scenario: Unchanged firmware

- **WHEN** the suite runs on the commit the goldens were recorded from
- **THEN** every golden matches

#### Scenario: Behaviour change

- **WHEN** the firmware's ramp table changes one level
- **THEN** the golden of a scenario that reaches that level mismatches, and the report names `reg.dac0_data` and the first differing lines

### Requirement: Explicit golden update

Goldens SHALL change only on an explicit update request. The update SHALL
write the projection of every golden scenario that runs, and report which
goldens changed. A missing golden SHALL be a failure without the update
request.

#### Scenario: Update

- **WHEN** the suite runs with the update request after a ramp change
- **THEN** the affected goldens are rewritten, the report lists them, and a following run without the request matches

#### Scenario: New scenario without golden

- **WHEN** a golden scenario has no golden file and no update is requested
- **THEN** the suite reports `golden_missing` for it as a failure

### Requirement: Golden time tolerance

A target's manifest MAY give a time tolerance for its goldens. The
comparison SHALL then require, for each channel, the same values in the same
order as in the golden, each within the tolerance of its golden time. Values
that a channel holds for less than 100 us SHALL be left out on both sides.

#### Scenario: Timing shift within the tolerance

- **GIVEN** a target with a time tolerance of 5 ms and a build whose code changes come 0.3 ms later with the same values
- **WHEN** the suite runs
- **THEN** the golden matches

#### Scenario: Timing shift beyond the tolerance

- **GIVEN** the same target and a build in which one blink comes 20 ms later
- **WHEN** the suite runs
- **THEN** the golden mismatches, and the report names the channel, the golden time and the actual time

#### Scenario: Writes that share a microsecond in one build only

- **GIVEN** the same target, and two writes to one channel that share a sim time in the golden and are 1 us apart in the run
- **WHEN** the suite runs
- **THEN** the golden matches

### Requirement: Goldens per backend

A target with two backends SHALL have separate goldens for each. A run SHALL
compare with, and update, only the goldens of its own backend. The goldens of
the AVR backend SHALL use a time tolerance. The report SHALL give each
golden's path.

#### Scenario: Update one backend

- **WHEN** `asil check --target fireflies/lume-x1/attiny1616 --backend avr --update-golden` runs
- **THEN** no golden of the host build changes

#### Scenario: Small firmware change

- **GIVEN** a firmware change that adds a few instructions and changes no behaviour
- **WHEN** the X4 suite runs on both backends
- **THEN** every golden matches without an update
