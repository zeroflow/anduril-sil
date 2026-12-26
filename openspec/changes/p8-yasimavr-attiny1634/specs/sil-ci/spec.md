# Spec Delta

## MODIFIED Requirements

### Requirement: Comparison job

The workflow SHALL run `asil compare` for `fireflies/lume-x1/attiny1616`, for
`hank/emisar-d3aa` and for `hank/emisar-d4k-3ch`, each as its own entry. A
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
