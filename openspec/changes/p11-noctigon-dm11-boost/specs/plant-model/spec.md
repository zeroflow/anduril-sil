# Spec Delta

## ADDED Requirements

### Requirement: Boost driver set by a PWM

The boost driver SHALL accept a PWM level as its data value. On `hank/noctigon-dm11/boost` the LED current SHALL
be proportional to the 15-bit level and SHALL be zero unless both the op-amp and the boost
converter are enabled.

#### Scenario: Ramp of the 0273

- **WHEN** the light model is evaluated for the PWM value of each ramp level from 1 to 150
- **THEN** no level gives less current than the level before, and level 150 gives the model's maximum current within 1 %

#### Scenario: One enable missing

- **WHEN** only one of the two enable pins is high
- **THEN** the LED current is 0

#### Scenario: Input current rises as the cell sags

- **WHEN** the light holds one level while the cell voltage falls, above the converter's lower limit
- **THEN** the LED current stays the same and the battery current rises

### Requirement: Protections act on the 0273 plant

With the plant, the firmware's own protections SHALL work on `hank/noctigon-dm11/boost`: an empty cell lowers
the light, and turbo is reduced when the light gets hot.

#### Scenario: Low voltage on the 0273

- **WHEN** the light runs on a cell that reaches the end of its charge
- **THEN** the firmware lowers the level in steps

#### Scenario: Turbo regulates on the 0273

- **WHEN** the light runs turbo from a full cell
- **THEN** the firmware lowers `dbg.level` below 150 before the end of the scenario, and the thermal regulation check holds

### Requirement: The 0273 follows its measurement

Once a real light has been recorded, the bench SHALL reproduce light and head temperature
of its turbo within 7 % and 1.5 °C, at listed times. Two recordings SHALL be compared, and
one of them SHALL not have been used for the fit. A time at which the bench misses a limit
SHALL be listed with its cause, and SHALL fail the test when it no longer misses.

#### Scenario: Repeatable check of the 0273

- **WHEN** the end-to-end tests run after the fit
- **THEN** they compare the turbo of the bench with both recordings, and fail when an unlisted time is beyond a limit

#### Scenario: Prediction before the comparison

- **WHEN** the bench is compared with the recording that was not used for the fit
- **THEN** the model, its prediction and the pass criteria were committed before that comparison, and the criteria hold
