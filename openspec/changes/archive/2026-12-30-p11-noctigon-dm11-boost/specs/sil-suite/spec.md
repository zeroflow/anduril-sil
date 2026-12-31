# Spec Delta

## ADDED Requirements

### Requirement: Suite for the 0273

The suite SHALL have a manifest for `hank/noctigon-dm11/boost` with the D4v2's scenarios, adapted to the light.
Boot, on-off, smooth and stepped ramp, turbo, battery check, lockout and aux configuration
SHALL have a golden for yasimavr. The suite SHALL also run in simavr, with the same
invariants and replays and without goldens.

#### Scenario: Suite of the 0273 on the lock commit

- **WHEN** `asil check --target hank/noctigon-dm11/boost --out sil-out` runs on the lock commit
- **THEN** the exit status is 0, and the aux colour chatter is the only known issue

#### Scenario: Suite of the 0273 in simavr

- **WHEN** the same suite runs with `--backend simavr`
- **THEN** the exit status is 0, and the report says that goldens were not compared

#### Scenario: Presses keep away from ticks on the 0273

- **WHEN** the scenarios with a golden run in both emulators
- **THEN** no press or release lies within 4 ms of a watchdog tick of the firmware

#### Scenario: Goldens of the 0273 do not depend on the plant

- **WHEN** the values of its light model change
- **THEN** all its goldens still match

#### Scenario: Other targets unchanged by the 0273

- **WHEN** the suites of all other targets run after this change
- **THEN** their goldens match without an update
