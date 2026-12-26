# Spec Delta

## ADDED Requirements

### Requirement: Flux falls with head temperature

When the LED model gives a flux loss per kelvin, the plant SHALL reduce the
luminous flux by that share for each kelvin of the head above 25 C, and raise
it below, but never below zero. The heat into the head SHALL follow from the
reduced flux. Without the value, the flux SHALL depend on the current alone.

#### Scenario: Same current, hotter head

- **GIVEN** an LED model with a flux loss of 0.0026 per kelvin
- **WHEN** the head is at 55 C and the LED current is the same as at 25 C
- **THEN** `plant.lumens` is 7.8 % lower than at 25 C, and the electrical power is the same

#### Scenario: Models without the value

- **WHEN** the plant suites of the D3AA and the D4K run
- **THEN** their traces are byte-identical to those before this change

### Requirement: Body as a second heat store

When the light model gives a body, the plant SHALL model it as a heat capacity
that exchanges heat only with the head, through a fixed conductance. It SHALL
start at the ambient temperature. Without a body, the thermal model SHALL be
the two nodes alone.

#### Scenario: Head rises fast, then slowly

- **GIVEN** a light model with a body
- **WHEN** a constant heat flows into the head
- **THEN** the head ends at the same temperature as without the body, and reaches it later

### Requirement: The X4 Stellar follows its measurement

With the start conditions of the measurement of 2026-12-26, the 0461 firmware
running against the X4 Stellar plant SHALL give the measured turbo curve
within the tolerances recorded with the check. The light SHALL be compared
from 26 s into turbo on, with a free scale factor, because the light before it
was disturbed; the head temperature SHALL be compared over the whole run.

#### Scenario: Repeatable check

- **WHEN** the end-to-end tests run
- **THEN** the light at every checked time from 26 s on and the head temperature at every checked time agree with the recording in `docs/hardware-checks/data/`
