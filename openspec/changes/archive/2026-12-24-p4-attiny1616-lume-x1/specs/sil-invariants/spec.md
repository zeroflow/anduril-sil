# Spec Delta

## ADDED Requirements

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
