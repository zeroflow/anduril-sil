# Spec Delta

## ADDED Requirements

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
