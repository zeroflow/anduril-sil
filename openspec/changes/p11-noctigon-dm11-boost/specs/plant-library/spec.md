# Spec Delta

## ADDED Requirements

### Requirement: Light model of the 0273

The library SHALL contain a light model for `hank/noctigon-dm11/boost`: a boost converter with four LEDs in
series, whose current follows the PWM level, and the light's RGB aux pins. It SHALL mark
each value as measured, fitted, taken from a named source, or estimated.

#### Scenario: Default start of the 0273

- **WHEN** `asil up a --target hank/noctigon-dm11/boost` runs without plant flags
- **THEN** the instance runs with the plant and an 18650 cell

#### Scenario: Aux colour of the 0273

- **WHEN** the light is in lockout at 3.75 V
- **THEN** the aux colour checks read the colour from the pins that the model names

### Requirement: LED model of the 519A up to 3 A

The library SHALL contain a model of the Nichia 519A from a published measurement up to at
least 3 A, naming the source. The existing 519A model SHALL stay unchanged.

#### Scenario: Lights with the existing model

- **WHEN** the plant scenarios of the D3AA and the D4K run after this change
- **THEN** their traces are byte-identical to those before
