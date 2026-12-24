# Spec Delta

## ADDED Requirements

### Requirement: Suite for the X4 Stellar

The suite SHALL have a manifest for `fireflies/lume-x1/attiny1616` that
covers the same scenarios as the D3AA manifest, each adapted to the light,
plus a sleep voltage scenario. Every D3AA scenario with a golden SHALL
have a 0461 golden.

#### Scenario: Suite on the lock commit

- **WHEN** `asil check --target fireflies/lume-x1/attiny1616 --out sil-out` runs on the lock commit
- **THEN** the exit status is 0, and the aux colour chatter is the only known issue

#### Scenario: Targets are independent

- **WHEN** the suite runs for one target
- **THEN** it runs no scenario, replay or known issue of the other target
