# sil-suite Specification

## Purpose

One command that runs everything the bench checks for a target, with
known open bugs accounted for, and leaves machine- and human-readable
results for CI and for people.

## Requirements

### Requirement: Suite manifest per target

Each target in the suite SHALL have a manifest in anduril-sil. It SHALL
list the scenarios, which of them have goldens, the extra invariants per
scenario (such as aux colour chatter), and the escape actions per UI
state. The default invariants SHALL apply to every scenario.

#### Scenario: Manifest for the D3AA

- **WHEN** the suite runs for `hank/emisar-d3aa`
- **THEN** it runs every scenario of the D3AA manifest, with the default invariants on all of them and the chatter check on the scenarios marked for it

#### Scenario: Target without a manifest

- **WHEN** the suite runs for a target without a manifest
- **THEN** it fails with `no_suite` and exit status 1

### Requirement: Run the suite

`asil check` SHALL build the target's firmware from the lock, run every
manifest scenario, check the invariants and goldens, apply the known
issues and run the target's replays. It SHALL write all results to the
`--out` directory.

#### Scenario: All checks pass

- **WHEN** `asil check --target hank/emisar-d3aa --out sil-out` runs on the lock commit
- **THEN** the exit status is 0, stdout holds one JSON object with the counts of passed, known and failed checks, and `sil-out` holds the verdict, JUnit XML, Markdown summary and the traces

#### Scenario: A check fails

- **WHEN** any invariant, golden or replay fails, or a known issue is stale
- **THEN** the exit status is 1, `error.code` is `checks_failed`, `error.detail` holds the counts and the verdict path, and the output directory is complete

### Requirement: Known issues

A known issue SHALL name a target, a scenario, an invariant, a reason and
a reference. A violation that matches a known issue SHALL be reported as
`known` and SHALL NOT fail the suite. A known issue whose violation does
not occur SHALL be reported as `stale` and SHALL fail the suite.

#### Scenario: Open upstream chatter

- **GIVEN** a known issue for the D3AA chatter scenario and the chatter invariant, referencing the canary replay
- **WHEN** the suite runs on the lock commit
- **THEN** the violation is reported as `known` and the suite does not fail because of it

#### Scenario: Upstream fixed it

- **WHEN** the lock moves to a commit where the chatter no longer occurs
- **THEN** the known issue is reported as `stale` and the suite fails until the entry is removed

### Requirement: Report files

The output directory SHALL hold:

- `verdict.json`: every check, its status (`pass`, `fail`, `known`, `stale`) and its details
- `junit.xml`: one test case per check
- `summary.md`: a Markdown summary with counts, failures first, then known issues and changed goldens
- `traces/`: the NDJSON trace of every run

#### Scenario: Summary content

- **WHEN** a run has one failing golden and one known issue
- **THEN** `summary.md` starts with the counts, lists the failing golden with its differing channels, then the known issue with its reason and reference

#### Scenario: JUnit for CI tools

- **WHEN** the suite has run
- **THEN** `junit.xml` parses as JUnit XML with one test case per invariant per scenario, per golden and per replay, and failed cases carry the violation report

### Requirement: Deterministic suite

Two suite runs on the same commit, manifest and lock SHALL give the same
verdict and byte-identical traces.

#### Scenario: Repeat

- **WHEN** `asil check` runs twice for the D3AA
- **THEN** `verdict.json` and every file under `traces/` are identical between the runs

### Requirement: Suite for the X4 Stellar

The suite SHALL have a manifest for `fireflies/lume-x1/attiny1616` that
covers the same scenarios as the D3AA manifest, each adapted to the light,
plus a sleep voltage scenario and the stepped ramp. Every D3AA scenario with a golden SHALL
have a 0461 golden. The suite SHALL run on both backends of the light with
the same scenarios, invariants, known issues and replays.

#### Scenario: Suite on the lock commit

- **WHEN** `asil check --target fireflies/lume-x1/attiny1616 --out sil-out` runs on the lock commit
- **THEN** the exit status is 0, and the aux colour chatter is the only known issue

#### Scenario: Suite on the AVR image

- **WHEN** the same command runs with `--backend avr`
- **THEN** the exit status is 0, and the aux colour chatter is the only known issue

#### Scenario: Duration on the AVR image

- **WHEN** that suite runs on a GitHub-hosted runner with the firmware already built
- **THEN** it finishes within 5 minutes

#### Scenario: Targets are independent

- **WHEN** the suite runs for one target
- **THEN** it runs no scenario, replay or known issue of the other target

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

### Requirement: Suite for the D3AA on both backends

The D3AA manifest SHALL include the stepped ramp and the sleep voltage
scenario. The suite SHALL run on both backends of the light with the same
scenarios, invariants, known issues and replays, and with separate goldens.

#### Scenario: D3AA suite on both backends

- **WHEN** `asil check --target hank/emisar-d3aa --out sil-out` runs on the lock commit, without `--backend` and with `--backend avr`
- **THEN** both exit with status 0, and the aux colour chatter is the only known issue

#### Scenario: Sleep voltage on the D3AA

- **WHEN** the battery voltage steps across a colour threshold while the light sleeps
- **THEN** the aux colour follows within the time of the sleep voltage check, on both backends

#### Scenario: Duration of the D3AA suite

- **WHEN** the suite runs on the AVR image on a GitHub-hosted runner with the firmware already built
- **THEN** it finishes within 5 minutes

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

### Requirement: Suite for the D1

The suite SHALL have a manifest for `hank/emisar-d1v2/nofet` with the 0273's scenarios, adapted to the light.
Boot, on-off, smooth and stepped ramp, turbo, battery check, lockout and aux configuration
SHALL have a golden for yasimavr. The suite SHALL also run in simavr, with the same
invariants and replays and without goldens.

#### Scenario: Suite of the D1 on the lock commit

- **WHEN** `asil check --target hank/emisar-d1v2/nofet --out sil-out` runs on the lock commit
- **THEN** the exit status is 0, and the aux colour chatter is the only known issue

#### Scenario: Suite of the D1 in simavr

- **WHEN** the same suite runs with `--backend simavr`
- **THEN** the exit status is 0, and the report says that goldens were not compared

#### Scenario: Presses keep away from ticks on the D1

- **WHEN** the scenarios with a golden run in both emulators
- **THEN** no press or release lies within 4 ms of a watchdog tick of the firmware

#### Scenario: Goldens of the D1 do not depend on the plant

- **WHEN** the values of its light model change
- **THEN** all its goldens still match

#### Scenario: Other targets unchanged by the D1

- **WHEN** the suites of all other targets run after this change
- **THEN** their goldens match without an update
