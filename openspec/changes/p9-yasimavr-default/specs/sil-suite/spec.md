# Spec Delta

## MODIFIED Requirements

### Requirement: Suite for the D4K

The suite SHALL have a manifest for `hank/emisar-d4k-3ch` that covers the
same scenarios as the X4 Stellar manifest, each adapted to the light, plus
the stepped ramp. Every X4 Stellar scenario with a golden SHALL have a D4K
golden. The manifest SHALL give the golden time tolerance. The suite SHALL also run
in simavr, with the same invariants, replays and known issues; goldens SHALL
be compared only for the default emulator.

#### Scenario: Suite on the lock commit

- **WHEN** `asil check --target hank/emisar-d4k-3ch --out sil-out` runs on the lock commit
- **THEN** the exit status is 0, and the aux colour chatter is the only known issue

#### Scenario: Suite in yasimavr

- **WHEN** the same suite runs with `--backend yasimavr`
- **THEN** the exit status is 0, the goldens are compared, and the verdict is the same as without the flag

#### Scenario: Duration

- **WHEN** that suite runs on a GitHub-hosted runner with the firmware already built
- **THEN** it finishes within 5 minutes

#### Scenario: Other targets unchanged

- **WHEN** the suites of the D3AA and the X4 Stellar run after this change
- **THEN** their goldens match without an update

#### Scenario: Suite in simavr

- **WHEN** the same suite runs with `--backend simavr`
- **THEN** the exit status is 0, and the report says that goldens were not compared

### Requirement: Suite for the D4S

The suite SHALL have a manifest for `hank/emisar-d4s` with the D4K's scenarios
that apply to a light without RGB aux LEDs, each adapted to the light. Boot,
on-off, smooth and stepped ramp, turbo, battery check, lockout and aux
configuration SHALL have a golden for the default emulator. The suite SHALL
also run in simavr, with the same invariants and replays and without goldens.

#### Scenario: Suite on the lock commit

- **WHEN** `asil check --target hank/emisar-d4s --out sil-out` runs on the lock commit
- **THEN** the exit status is 0, with no known issue

#### Scenario: Suite in yasimavr

- **WHEN** the same suite runs with `--backend yasimavr`
- **THEN** the exit status is 0, the goldens are compared, and the verdict is the same as without the flag

#### Scenario: Stepped ramp

- **WHEN** the stepped ramp scenario runs
- **THEN** the light visits the steps of the stepped ramp and no level between them while the button is held

#### Scenario: Presses keep away from ticks

- **WHEN** the scenarios with a golden run in both emulators
- **THEN** no press or release lies within 4 ms of a watchdog tick of the firmware

#### Scenario: Other targets unchanged

- **WHEN** the suites of the D4K, the D3AA and the X4 Stellar run after this change
- **THEN** their goldens match without an update

#### Scenario: Suite of the D4S in simavr

- **WHEN** the same suite runs with `--backend simavr`
- **THEN** the exit status is 0, and the report says that goldens were not compared
