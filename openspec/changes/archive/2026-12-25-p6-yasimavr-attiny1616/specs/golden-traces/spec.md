# Spec Delta

## ADDED Requirements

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
