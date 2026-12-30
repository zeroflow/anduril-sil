# Spec Delta

## ADDED Requirements

### Requirement: Suite for the D4v2

The suite SHALL have a manifest for `hank/emisar-d4v2` with the D4K's scenarios,
adapted to the light. Boot, on-off, smooth and stepped ramp, turbo, battery check,
lockout and aux configuration SHALL have a golden for yasimavr. The suite SHALL also
run in simavr, with the same invariants and replays and without goldens.

#### Scenario: Suite on the lock commit

- **WHEN** `asil check --target hank/emisar-d4v2 --out sil-out` runs on the lock commit
- **THEN** the exit status is 0, and the aux colour chatter is the only known issue

#### Scenario: Suite of the D4v2 in simavr

- **WHEN** the same suite runs with `--backend simavr`
- **THEN** the exit status is 0, and the report says that goldens were not compared

#### Scenario: Presses keep away from ticks on the D4v2

- **WHEN** the scenarios with a golden run in both emulators
- **THEN** no press or release lies within 4 ms of a watchdog tick of the firmware

#### Scenario: Goldens do not depend on the plant

- **WHEN** the values of the D4v2 light model change
- **THEN** all goldens of the D4v2 still match

#### Scenario: Other targets unchanged by the D4v2

- **WHEN** the suites of all other targets run after this change
- **THEN** their goldens match without an update
