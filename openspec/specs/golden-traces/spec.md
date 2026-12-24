# golden-traces Specification

## Purpose

Checked-in reference traces per target, cut down to behaviour a reviewer
can read, so that any change of firmware behaviour shows up as a diff and
a refactor can prove it changed nothing.

## Requirements

### Requirement: Golden projection

A golden SHALL be the projection of a scenario's trace. It SHALL keep
input changes, `dbg.*` and the register outputs that the projection does
not exclude. It SHALL drop the clock prescaler, `sleep`, ADC and ADC
reference channels. It SHALL keep one line per channel per sim time, with
the value at that sim time's frame boundary.

#### Scenario: Clock churn removed

- **WHEN** the D3AA ramp scenario is projected
- **THEN** the golden holds no `reg.clkctrl_*`, `sleep` or `reg.adc0_*` line and holds the `reg.dac0_data` changes

#### Scenario: Frame collapse

- **GIVEN** a trace in which a channel changes three times at one sim time
- **WHEN** it is projected
- **THEN** the golden holds one line for that channel at that sim time, with the last value

### Requirement: Golden comparison

The suite SHALL compare the projection of each golden scenario with its
checked-in golden, byte for byte. On a mismatch it SHALL report the
scenario, the number of differing lines, the channels that differ, and
the first differing lines of both sides.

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
