# Spec Delta

## ADDED Requirements

### Requirement: D4S light model

The library SHALL contain a light model for `hank/emisar-d4s` with two
channels that feed the same four LEDs: the three 7135 regulators and the FET. It
SHALL mark every value without a source as an estimate, including the battery,
LED and thermal data that stand in for the real parts.

#### Scenario: Default start on the D4S

- **WHEN** `asil up a --target hank/emisar-d4s` runs without plant flags
- **THEN** the instance runs with the plant and the light model's default battery

#### Scenario: Regulated range

- **WHEN** only the 7135 channel runs at full duty on a full cell
- **THEN** the LED current is 1.05 A within 1 %

#### Scenario: Turbo

- **WHEN** the light runs at level 150 on a full cell
- **THEN** the 7135 channel carries no current, and the FET current is what the cell voltage allows, at most the channel's maximum
