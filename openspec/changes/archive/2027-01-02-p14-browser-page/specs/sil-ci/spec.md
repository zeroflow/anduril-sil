# sil-ci delta

## MODIFIED Requirements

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
