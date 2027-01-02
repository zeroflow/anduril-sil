# sil-ci Specification

## Purpose

Run the bench's tests and the suite on every push and pull request in
GitHub Actions, on GitHub-hosted runners, with results visible on the run
page and downloadable.

## Requirements

### Requirement: Workflow triggers and runners

anduril-sil SHALL have a GitHub Actions workflow `sil`. It SHALL run on
pushes to `main` and `claude/main`, on pull requests and on manual
dispatch. It SHALL run on GitHub-hosted Ubuntu runners and use no
secrets, no self-hosted runner and no Docker.

#### Scenario: Pull request

- **WHEN** a pull request against `main` is opened
- **THEN** the `sil` workflow runs on a GitHub-hosted runner without any repository secret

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

A `unit` job SHALL run the Go unit tests and the fork's C unit tests. A matrix job
`e2e-golden` SHALL run the e2e tests of the golden and comparison group, and a matrix job
`e2e-rest` all other e2e tests, both in parts. A rule SHALL decide which part runs a test, not a
list of names, and it SHALL spread the tests of one kind over the parts. A `test` job
SHALL fail unless all these e2e jobs succeeded and every e2e test of the package ran in
exactly one of them. Any failure SHALL fail its job.

#### Scenario: Unit test failure

- **WHEN** a Go unit test fails
- **THEN** the `unit` job fails and the workflow run is marked failed

#### Scenario: New e2e test

- **WHEN** a commit adds an e2e test
- **THEN** exactly one part of `e2e-golden` or `e2e-rest` runs it, depending on whether its name matches the group's pattern, without any change to the workflow or the Makefile

#### Scenario: New light

- **WHEN** a commit adds the tests of a new light, one of each kind
- **THEN** no part gets more than one test more than another part of its group

#### Scenario: Parts do not fit together

- **WHEN** a part is missing from the matrix, or the entries name different numbers of parts
- **THEN** the `test` job fails and names each test that ran in no job or in more than one

#### Scenario: An e2e job fails or is skipped

- **WHEN** one part of `e2e-golden` or `e2e-rest` does not succeed
- **THEN** the `test` job is red, not skipped

### Requirement: Suite job per target

A `sil` job SHALL run `asil check` once per entry of its matrix:
`hank/emisar-d3aa` and `fireflies/lume-x1/attiny1616`, each on the host build
and on the AVR image, and `hank/emisar-d4k-3ch`, `hank/emisar-d4s`,
`hank/emisar-d4v2`, `hank/noctigon-dm11/boost` and `hank/emisar-d1v2/nofet` in yasimavr. No other job but the
comparison SHALL run a whole suite. An entry's failure SHALL leave the others running. The entries on
the host build SHALL be a job that does not wait for yasimavr.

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

#### Scenario: D4v2 entry

- **WHEN** the workflow runs
- **THEN** the `sil` job has one entry for `hank/emisar-d4v2`, with its own artifact and job summary

#### Scenario: 0273 entry

- **WHEN** the workflow runs
- **THEN** the `sil` job has one entry for `hank/noctigon-dm11/boost`, with its own artifact and job summary

#### Scenario: D1 entry

- **WHEN** the workflow runs
- **THEN** the `sil` job has one entry for `hank/emisar-d1v2/nofet`, with its own artifact and job summary

### Requirement: Artifacts and job summary

Each suite matrix entry SHALL upload its output directory as an artifact
named after the target, also when the suite fails. It SHALL append the
suite's `summary.md` to the job summary.

#### Scenario: Failing golden

- **WHEN** a golden mismatches in CI
- **THEN** the job fails, its job summary shows the failing golden and the differing channels, and the artifact holds the traces and `verdict.json`

### Requirement: Comparison job

The workflow SHALL run `asil compare` for `fireflies/lume-x1/attiny1616`, for
`hank/emisar-d3aa`, for `hank/emisar-d4k-3ch`,
for `hank/emisar-d4s`, for `hank/emisar-d4v2`, for
`hank/noctigon-dm11/boost` and for `hank/emisar-d1v2/nofet`, each as its own entry. A
difference beyond the tolerances SHALL fail the workflow. The job SHALL
upload the report and append its summary to the job summary, also on
failure.

#### Scenario: Host build drifts away

- **WHEN** a commit makes the two backends of the X4 differ beyond the tolerance
- **THEN** the comparison job fails, and its summary names the scenario and the channel

#### Scenario: D3AA drifts away

- **WHEN** a commit makes the two backends of the D3AA differ beyond the tolerance
- **THEN** the D3AA entry fails, and the X4 entry still runs

#### Scenario: Emulators drift apart

- **WHEN** a commit changes an emulator's lock or patches so that the D4K's two emulators differ beyond the tolerance
- **THEN** the D4K entry fails, and its summary names the scenario, the channel and both emulators

#### Scenario: Emulators drift apart on the D4S

- **WHEN** a commit makes the two emulators of the D4S differ beyond the tolerance
- **THEN** the D4S entry fails, and the D4K entry still runs

#### Scenario: Emulators drift apart on the D4v2

- **WHEN** a commit makes the two emulators of the D4v2 differ beyond the tolerance
- **THEN** the D4v2 entry fails, and the other entries still run

#### Scenario: Emulators drift apart on the 0273

- **WHEN** a commit makes the two emulators of the 0273 differ beyond the tolerance
- **THEN** its entry fails, and the other entries still run

#### Scenario: Emulators drift apart on the D1

- **WHEN** a commit makes the two emulators of the D1 differ beyond the tolerance
- **THEN** its entry fails, and the other entries still run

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

### Requirement: Browser tests of the web page

A `uitest` job SHALL run the browser tests of the web page with the browser of the runner image, and SHALL NOT wait
for the emulator. A missing browser SHALL fail the job. The `test` job SHALL fail unless `uitest` succeeded.

#### Scenario: No browser

- **WHEN** the runner image has no Chrome
- **THEN** the `uitest` job and the `test` job are red, not skipped

#### Scenario: A browser test fails

- **WHEN** a browser test fails
- **THEN** the `uitest` job and the `test` job are red

### Requirement: Browser core job

The workflow SHALL build the browser core with a pinned Emscripten once, compare it with `asil` for every light, and test the
page that runs on it, in jobs that no other job needs. The comparison SHALL be split over several jobs, and every scenario
SHALL be compared in exactly one of them. The job `browser` SHALL fail on any difference, on a failed or missing part, and
when a scenario was compared not at all or twice.

#### Scenario: Emscripten cannot be fetched

- **WHEN** the build of the browser core fails because its compiler is not available
- **THEN** all firmware jobs still run and give their results, and the run shows the job `browser` as failed

#### Scenario: The plant changes

- **WHEN** a commit changes the plant's C++ code
- **THEN** the jobs compare the changed plant in both builds

#### Scenario: A part is missing

- **WHEN** the matrix no longer has one of the parts, or its job did not run
- **THEN** the job `browser` is red and names the scenarios that were not compared
