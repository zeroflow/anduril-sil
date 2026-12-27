# Spec Delta

## ADDED Requirements

### Requirement: Suite for the D4S

The suite SHALL have a manifest for `hank/emisar-d4s` with the D4K's scenarios
that apply to a light without RGB aux LEDs, each adapted to the light. Boot,
on-off, smooth and stepped ramp, turbo, battery check, lockout and aux
configuration SHALL have a golden for the default emulator. The suite SHALL
also run in yasimavr, with the same invariants and replays and without goldens.

#### Scenario: Suite on the lock commit

- **WHEN** `asil check --target hank/emisar-d4s --out sil-out` runs on the lock commit
- **THEN** the exit status is 0, with no known issue

#### Scenario: Suite in yasimavr

- **WHEN** the same suite runs with `--backend yasimavr`
- **THEN** the exit status is 0, and the report says that goldens were not compared

#### Scenario: Stepped ramp

- **WHEN** the stepped ramp scenario runs
- **THEN** the light visits the steps of the stepped ramp and no level between them while the button is held

#### Scenario: Presses keep away from ticks

- **WHEN** the scenarios with a golden run in both emulators
- **THEN** no press or release lies within 4 ms of a watchdog tick of the firmware

#### Scenario: Other targets unchanged

- **WHEN** the suites of the D4K, the D3AA and the X4 Stellar run after this change
- **THEN** their goldens match without an update
