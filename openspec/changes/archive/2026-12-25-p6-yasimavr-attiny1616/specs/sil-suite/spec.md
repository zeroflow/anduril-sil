# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: Backend settings in the manifest

A manifest MAY hold settings for the AVR backend of a target that has two:
the golden time tolerance and the settle time. They SHALL apply only to runs
on that backend. Every report file SHALL name the backend.

#### Scenario: Host stays strict

- **WHEN** the X4 suite runs on the host build
- **THEN** its goldens are compared byte for byte, and its verdict names the backend `host`

#### Scenario: Settings without the backend

- **WHEN** the manifest of a target without an AVR backend has such settings
- **THEN** the suite fails with `invalid_argument` naming the field
