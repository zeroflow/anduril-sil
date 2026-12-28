## ADDED Requirements

### Requirement: One yasimavr build per run

yasimavr SHALL be built at most once per run, by the job `yasimavr`, and kept in the
cache between runs. Every job that runs an AVR image in yasimavr SHALL wait for that job
and use its build; other jobs SHALL not wait. A build SHALL be used only if lock, patches,
package list, build script, Python version and compiler version are the same. A failed
build SHALL fail every job that waits for it.

#### Scenario: Emulator changed

- **WHEN** a commit changes a yasimavr patch
- **THEN** the job `yasimavr` builds it, and all jobs that wait for it use that build

#### Scenario: Emulator does not build

- **WHEN** a yasimavr patch does not apply
- **THEN** the job `yasimavr` and all jobs that wait for it are red, none is skipped, and `unit` and the suites on the host build still run

#### Scenario: Another compiler on the runner

- **WHEN** a job's runner has another compiler version than the one that built yasimavr
- **THEN** the job builds yasimavr itself and shows a warning

#### Scenario: No cache

- **WHEN** no cache entry can be read or saved
- **THEN** the run builds yasimavr once, and every job uses that build

## MODIFIED Requirements

### Requirement: Firmware sources in CI

The workflow SHALL fetch the fork at the commit named in `anduril.lock`
from the lock's public URL. It SHALL install the Microchip DFP with the
fork's own installer, cached by the installer's content. For emulated
targets it SHALL fetch the emulator at the commit named in its lock file
and install the AVR toolchain from the runner's package archive.

#### Scenario: Lock bump

- **WHEN** a commit changes the lock commit
- **THEN** the workflow builds from the new fork commit without any other change to the workflow

#### Scenario: Emulator unchanged

- **WHEN** a commit changes only a scenario
- **THEN** the workflow uses the cached yasimavr build

#### Scenario: Emulator bump

- **WHEN** a commit changes the emulator's lock commit
- **THEN** the workflow builds from the new emulator commit without any other change to the workflow

### Requirement: Test jobs

A `unit` job SHALL run the Go unit tests and the fork's C unit tests. A `test` job
SHALL run the e2e tests outside the golden and comparison group. An `e2e-golden` job SHALL
run the e2e tests of that group. Every e2e test SHALL run in exactly one of
`test` and `e2e-golden`. Any failure SHALL fail its job.

#### Scenario: Unit test failure

- **WHEN** a Go unit test fails
- **THEN** the `unit` job fails and the workflow run is marked failed

#### Scenario: New e2e test

- **WHEN** a commit adds an e2e test whose name does not match the group's pattern
- **THEN** the `test` job runs it, without any change to the workflow or the Makefile

### Requirement: Suite job per target

A `sil` job SHALL run `asil check` once per entry of its matrix, which is
`hank/emisar-d3aa` and `fireflies/lume-x1/attiny1616`, each on the host build
and on the AVR image, and `hank/emisar-d4k-3ch` and `hank/emisar-d4s` in yasimavr. No other job SHALL
run a whole suite, apart from the comparison.
An entry's failure SHALL leave the others running. The entries on the host build SHALL be a
job of their own that does not wait for yasimavr.

#### Scenario: D3AA entry

- **WHEN** the workflow runs
- **THEN** the `sil` job has a matrix entry for `hank/emisar-d3aa` that runs `asil check` for it

#### Scenario: D4K entry

- **WHEN** the workflow runs
- **THEN** the `sil` job has a matrix entry for `hank/emisar-d4k-3ch`, with its own artifact and job summary

#### Scenario: X4 Stellar entry

- **WHEN** the workflow runs
- **THEN** the `sil` job has a matrix entry for `fireflies/lume-x1/attiny1616`, with its own artifact and job summary

#### Scenario: X4 Stellar on the AVR image

- **WHEN** the workflow runs
- **THEN** the `sil` job has a separate entry for the X4's AVR image, with its own artifact and job summary

#### Scenario: D3AA on the AVR image

- **WHEN** the workflow runs
- **THEN** the `sil` job has a separate entry for the D3AA's AVR image, with its own artifact and job summary

#### Scenario: D4S entries

- **WHEN** the workflow runs
- **THEN** the `sil` job has one entry for `hank/emisar-d4s`, with its own artifact and job summary
