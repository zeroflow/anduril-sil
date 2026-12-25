## ADDED Requirements

### Requirement: Suite for the D4K

The suite SHALL have a manifest for `hank/emisar-d4k-3ch` that covers the
same scenarios as the X4 Stellar manifest, each adapted to the light, plus
the stepped ramp. Every X4 Stellar scenario with a golden SHALL have a D4K
golden. The manifest SHALL give the golden time tolerance.

#### Scenario: Suite on the lock commit

- **WHEN** `asil check --target hank/emisar-d4k-3ch --out sil-out` runs on the lock commit
- **THEN** the exit status is 0, and the aux colour chatter is the only known issue

#### Scenario: Duration

- **WHEN** that suite runs on a GitHub-hosted runner with the firmware already built
- **THEN** it finishes within 5 minutes

#### Scenario: Other targets unchanged

- **WHEN** the suites of the D3AA and the X4 Stellar run after this change
- **THEN** their goldens match without an update
