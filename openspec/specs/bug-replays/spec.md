# bug-replays Specification

## Purpose

Proof that each check catches a real bug: a replay runs one scenario and
one check on a firmware with the bug and on one without it, and passes
only if the check tells them apart.

## Requirements

### Requirement: Replay definition

A replay SHALL name a target, a scenario, one invariant, a patch file kept
in anduril-sil, the patch direction (forward or reverse), and which
variant carries the bug (the lock commit or the patched build). It SHALL
carry a reference to the bug (upstream commit, issue or spike).

#### Scenario: Invalid replay

- **WHEN** a replay names an unknown invariant, a missing scenario or a missing patch file
- **THEN** the suite reports `invalid_replay` naming the file and the field, and runs no replay from that file

### Requirement: Replay pass rule

A replay SHALL pass only if its invariant is violated on the variant with
the bug and holds on the other variant. Any other outcome SHALL fail the
replay and report both verdicts.

#### Scenario: Aux colour chatter canary

- **GIVEN** the replay with the hysteresis patch applied forward, the bug on the lock commit, and the chatter scenario
- **WHEN** the suite runs it
- **THEN** the check is violated on the lock commit, holds on the patched build, and the replay passes

#### Scenario: Post-off flash

- **GIVEN** the replay with upstream `4154e46` applied in reverse, the bug on the patched build, and the power-off check
- **WHEN** the suite runs it
- **THEN** the check holds on the lock commit, is violated on the patched build, and the replay passes

#### Scenario: Check blind to the bug

- **WHEN** a replay's invariant holds on both variants
- **THEN** the replay fails with both verdicts in the report

### Requirement: Patch that does not apply

A patch that does not apply cleanly to the lock commit SHALL fail its
replay with `patch_failed`, naming the patch and the first rejected file.
It SHALL NOT fail the rest of the suite.

#### Scenario: Upstream moved on

- **WHEN** the lock moves to a commit where the replay's patch no longer applies
- **THEN** that replay fails with `patch_failed`, and the other checks still run and report

### Requirement: Replays on the attiny1616

The suite of `fireflies/lume-x1/attiny1616` SHALL replay, on each backend, the
sleep voltage failure that upstream describes in `847485c` (a measurement
cannot finish because the CPU sleeps in a mode that stops the ADC), and the
aux colour chatter canary. A replay whose patch re-creates a bug in current
sources, instead of reverting the original fix, SHALL say so in its
reference.

#### Scenario: Broken sleep voltage measurement

- **GIVEN** the replay whose patch makes the attiny1616 measure in a sleep mode that stops the ADC, with a measurement longer than the CPU's time awake between two measurements, and the bug on the patched build
- **WHEN** the suite runs it
- **THEN** on both backends the sleep voltage check holds on the lock commit, is violated on the patched build, and the replay passes

#### Scenario: The sleep mode is the cause

- **GIVEN** the same patch without the change of the sleep mode
- **WHEN** the sleep voltage scenario runs on both backends
- **THEN** the sleep voltage check holds

#### Scenario: Canary on 0461

- **GIVEN** the replay with the hysteresis patch applied forward, the bug on the lock commit, and the 0461 chatter scenario
- **WHEN** the suite runs it
- **THEN** the chatter check is violated on the lock commit, holds on the patched build, and the replay passes

### Requirement: Replays on the attiny1634

The suite of `hank/emisar-d4k-3ch` SHALL replay the thermal regulation bug
that upstream fixed in `43c020c`, and the aux colour chatter canary, on each
emulator the target has. The
thermal replay re-creates the bug on another light than the original, and
its reference SHALL say so.

#### Scenario: Step-down floor too high

- **GIVEN** the replay whose patch raises the lowest thermal step-down level to the end of the regulated range, with the bug on the patched build
- **WHEN** the suite runs it
- **THEN** the thermal regulation check holds on the lock commit, is violated on the patched build, and the replay passes

#### Scenario: Canary on the D4K

- **GIVEN** the replay with the hysteresis patch applied forward, the bug on the lock commit, and the D4K chatter scenario
- **WHEN** the suite runs it
- **THEN** the chatter check is violated on the lock commit, holds on the patched build, and the replay passes

#### Scenario: Replays in yasimavr

- **WHEN** both replays run with `--backend yasimavr`
- **THEN** each passes, with the same check violated on the same build as in simavr

### Requirement: Replays on the avr32dd20

The suite of `hank/emisar-d3aa` SHALL replay the aux colour chatter canary and
the post-off flash on each backend.

#### Scenario: Canary on the D3AA

- **GIVEN** the replay with the hysteresis patch applied forward and the bug on the lock commit
- **WHEN** the suite runs it on each backend
- **THEN** on both the chatter check is violated on the lock commit, holds on the patched build, and the replay passes

#### Scenario: Post-off flash on the D3AA

- **GIVEN** the replay with upstream `4154e46` applied in reverse
- **WHEN** the suite runs it on each backend
- **THEN** on both the power-off check holds on the lock commit, is violated on the patched build, and the replay passes

### Requirement: Replays on the attiny85

The suite of `hank/emisar-d4s` SHALL replay the thermal regulation bug that
upstream fixed in `43c020c`, on each emulator. The replay re-creates the bug on
another light than the original, and its reference SHALL say so.

#### Scenario: Step-down floor too high on the D4S

- **GIVEN** the replay whose patch raises the lowest thermal step-down level to the end of the regulated range, with the bug on the patched build
- **WHEN** the suite runs it in simavr and in yasimavr
- **THEN** in both the thermal regulation check holds on the lock commit, is violated on the patched build, and the replay passes

### Requirement: Replays on the D4v2

The suite of `hank/emisar-d4v2` SHALL replay the aux colour chatter and the thermal
regulation bug that upstream fixed in `43c020c`, on each emulator. The second one
re-creates the bug on another light than the original, and its reference SHALL say so.

#### Scenario: Canary on the D4v2

- **GIVEN** the replay with the hysteresis patch applied forward and the bug on the lock commit
- **WHEN** the suite runs it
- **THEN** the chatter check is violated on the lock commit, holds on the patched build, and the replay passes

#### Scenario: Step-down floor too high on the D4v2

- **GIVEN** the replay whose patch raises the lowest thermal step-down level to 130, with the bug on the patched build
- **WHEN** the suite runs it
- **THEN** the thermal regulation check holds on the lock commit, is violated on the patched build, and the replay passes

### Requirement: Replays on the 0273

The suite of `hank/noctigon-dm11/boost` SHALL replay the aux colour chatter and the thermal regulation bug that
upstream fixed in `43c020c`, on each emulator. The second one re-creates the bug on another
light than the original, and its reference SHALL say so.

#### Scenario: Canary on the 0273

- **GIVEN** the replay with the hysteresis patch applied forward and the bug on the lock commit
- **WHEN** the suite runs it
- **THEN** the chatter check is violated on the lock commit, holds on the patched build, and the replay passes

#### Scenario: Step-down floor too high on the 0273

- **GIVEN** the replay whose patch raises the lowest thermal step-down level to 130, with the bug on the patched build
- **WHEN** the suite runs it
- **THEN** the thermal regulation check holds on the lock commit, is violated on the patched build, and the replay passes

### Requirement: Replays on the D1

The suite of `hank/emisar-d1v2/nofet` SHALL replay the aux colour chatter and the thermal regulation bug that
upstream fixed in `43c020c`, on each emulator. The second one re-creates the bug on another
light than the original, and its reference SHALL say so.

#### Scenario: Canary on the D1

- **GIVEN** the replay with the hysteresis patch applied forward and the bug on the lock commit
- **WHEN** the suite runs it
- **THEN** the chatter check is violated on the lock commit, holds on the patched build, and the replay passes

#### Scenario: Step-down floor too high on the D1

- **GIVEN** the replay whose patch raises the lowest thermal step-down level to 130, with the bug on the patched build
- **WHEN** the suite runs it
- **THEN** the thermal regulation check holds on the lock commit, is violated on the patched build, and the replay passes
