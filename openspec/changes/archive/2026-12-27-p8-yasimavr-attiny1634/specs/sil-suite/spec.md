# Spec Delta

## MODIFIED Requirements

### Requirement: Suite for the D4K

The suite SHALL have a manifest for `hank/emisar-d4k-3ch` that covers the
same scenarios as the X4 Stellar manifest, each adapted to the light, plus
the stepped ramp. Every X4 Stellar scenario with a golden SHALL have a D4K
golden. The manifest SHALL give the golden time tolerance. The suite SHALL also run
in yasimavr, with the same invariants, replays and known issues; goldens SHALL
be compared only for the default emulator.

#### Scenario: Suite on the lock commit

- **WHEN** `asil check --target hank/emisar-d4k-3ch --out sil-out` runs on the lock commit
- **THEN** the exit status is 0, and the aux colour chatter is the only known issue

#### Scenario: Suite in yasimavr

- **WHEN** the same suite runs with `--backend yasimavr`
- **THEN** the exit status is 0, the known issue is the same, and the report says that goldens were not compared

#### Scenario: Duration

- **WHEN** that suite runs on a GitHub-hosted runner with the firmware already built
- **THEN** it finishes within 5 minutes

#### Scenario: Other targets unchanged

- **WHEN** the suites of the D3AA and the X4 Stellar run after this change
- **THEN** their goldens match without an update

### Requirement: Backend settings in the manifest

A manifest MAY hold settings for each further backend of a target that has
more than one: the golden time tolerance, the settle time, and whether goldens are
compared. They SHALL apply only to runs
on that backend. Every report file SHALL name the backend.

A manifest MAY give the check of the level variable a settle time of its own,
which holds on every backend. It SHALL be the longest delay measured plus a
margin, both stated beside it.

#### Scenario: Level settle time of the D4K

- **WHEN** the level variable of the D4K follows the PWM after 247 us
- **THEN** `level_zero` passes, and it fails after more than 300 us, while aux colours keep 200 us

#### Scenario: Host stays strict

- **WHEN** the X4 suite runs on the host build
- **THEN** its goldens are compared byte for byte, and its verdict names the backend `host`

#### Scenario: Settings without the backend

- **WHEN** the manifest of a target without an AVR backend has such settings
- **THEN** the suite fails with `invalid_argument` naming the field
