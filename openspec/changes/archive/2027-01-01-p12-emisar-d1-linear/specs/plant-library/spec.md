# Spec Delta

## ADDED Requirements

### Requirement: Light model of the D1

The library SHALL contain a light model for `hank/emisar-d1v2/nofet`: one linear channel with one LED,
whose duty is relative to the PWM period of the level, and the light's RGB aux pins. It SHALL mark
each value as measured, fitted, taken from a named source, or estimated.

#### Scenario: Default start of the D1

- **WHEN** `asil up a --target hank/emisar-d1v2/nofet` runs without plant flags
- **THEN** the instance runs with the plant and an 18650 cell

### Requirement: LED model of the SFT-40

The library SHALL contain a model of the Luminus SFT-40 with 6500 K from a published measurement up
to at least 9 A, naming the source.

#### Scenario: Other lights and the new LED

- **WHEN** the plant scenarios of all other lights run after this change
- **THEN** their traces are byte-identical to those before
