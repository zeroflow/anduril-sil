# sil-ci delta

## ADDED Requirements

### Requirement: Browser core job

The workflow SHALL build the browser core with a pinned Emscripten and compare it with `asil` for every light, in a job
that no other job needs. The job SHALL fail on any difference.

#### Scenario: Emscripten cannot be fetched

- **WHEN** the browser job fails because its compiler is not available
- **THEN** all firmware jobs still run and give their results, and the run shows the browser job as failed

#### Scenario: The plant changes

- **WHEN** a commit changes the plant's C++ code
- **THEN** the job compares the changed plant in both builds
