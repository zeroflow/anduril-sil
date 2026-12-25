# Spec Delta

## MODIFIED Requirements

### Requirement: Start an instance

`asil up NAME` SHALL build the firmware for `--target` (default
`hank/emisar-d3aa`) and `--backend` from the fork commit pinned in `anduril.lock`, or use
`--fw BINARY`. It then starts a supervisor process that outlives the
command and returns once the firmware has completed the sim-bus handshake.
The result SHALL name the instance, the supervisor PID, the target, the
fork commit, the backend, the time mode and the speed.

#### Scenario: Up and ready

- **WHEN** `asil up a` runs
- **THEN** it exits 0 after the handshake, and `asil status a` right after reports phase `ready`, target `hank/emisar-d3aa` and the commit from `anduril.lock`

#### Scenario: Supervisor fails to start

- **WHEN** the firmware exits before the handshake completes
- **THEN** `asil up` fails with exit status 2, `error.code` `serve_failed`, and the end of the supervisor log in `error.detail`, and no live instance is left behind

## ADDED Requirements

### Requirement: EEPROM is shared between backends

An instance's EEPROM SHALL belong to its target, not to its backend.

#### Scenario: Change the backend

- **GIVEN** an X4 instance on the host build that left the Simple UI and was stopped
- **WHEN** it starts again with `--backend avr`
- **THEN** it starts in the Advanced UI
