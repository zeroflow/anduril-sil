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

#### Scenario: Emulator bump

- **WHEN** a commit changes the emulator's lock commit
- **THEN** the workflow builds from the new emulator commit without any other change to the workflow

### Requirement: Test job

A `test` job SHALL run the Go unit tests, the fork's C unit tests and the
e2e scenarios. Any failure SHALL fail the job.

#### Scenario: Unit test failure

- **WHEN** a Go unit test fails
- **THEN** the `test` job fails and the workflow run is marked failed

### Requirement: Suite job per target

A `sil` job SHALL run `asil check` once per target in its matrix, which
is `hank/emisar-d3aa`, `fireflies/lume-x1/attiny1616` and
`hank/emisar-d4k-3ch`. A target's failure SHALL fail its matrix entry and leave the others running.

#### Scenario: D3AA entry

- **WHEN** the workflow runs
- **THEN** the `sil` job has a matrix entry for `hank/emisar-d3aa` that runs `asil check` for it

#### Scenario: D4K entry

- **WHEN** the workflow runs
- **THEN** the `sil` job has a matrix entry for `hank/emisar-d4k-3ch`, with its own artifact and job summary

#### Scenario: X4 Stellar entry

- **WHEN** the workflow runs
- **THEN** the `sil` job has a matrix entry for `fireflies/lume-x1/attiny1616`, with its own artifact and job summary

### Requirement: Artifacts and job summary

Each suite matrix entry SHALL upload its output directory as an artifact
named after the target, also when the suite fails. It SHALL append the
suite's `summary.md` to the job summary.

#### Scenario: Failing golden

- **WHEN** a golden mismatches in CI
- **THEN** the job fails, its job summary shows the failing golden and the differing channels, and the artifact holds the traces and `verdict.json`
