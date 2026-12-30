# Spec Delta

## ADDED Requirements

### Requirement: D4v2 light model

The library SHALL contain a light model for `hank/emisar-d4v2` with two channels that
feed the same four LEDs, the 7135 regulator and the FET, both with a variable period,
and with the light's RGB aux pins. It SHALL mark each value as measured, taken from a
named source, or estimated.

#### Scenario: Default start on the D4v2

- **WHEN** `asil up a --target hank/emisar-d4v2` runs without plant flags
- **THEN** the instance runs with the plant and an 18650 cell

#### Scenario: Regulated range of the D4v2

- **WHEN** only the 7135 channel runs at full duty on a full cell
- **THEN** the LED current is 0.35 A within 1 %, or within 1 % of the measured value once there is one

#### Scenario: Aux colour of the D4v2

- **WHEN** the D4v2 is in lockout at 3.75 V
- **THEN** the aux colour checks read the colour from the pins that the model names
