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

#### Scenario: Emulator bump

- **WHEN** a commit changes the emulator's lock commit
- **THEN** the workflow builds from the new emulator commit without any other change to the workflow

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
