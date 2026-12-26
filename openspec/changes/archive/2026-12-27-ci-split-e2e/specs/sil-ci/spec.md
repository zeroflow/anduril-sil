## RENAMED Requirements

- FROM: `### Requirement: Test job`
- TO: `### Requirement: Test jobs`

## MODIFIED Requirements

### Requirement: Test jobs

A `test` job SHALL run the Go unit tests, the fork's C unit tests and the
e2e tests outside the golden and comparison group. An `e2e-golden` job SHALL
run the e2e tests of that group. Every e2e test SHALL run in exactly one of
the two jobs. Any failure SHALL fail its job.

#### Scenario: Unit test failure

- **WHEN** a Go unit test fails
- **THEN** the `test` job fails and the workflow run is marked failed

#### Scenario: New e2e test

- **WHEN** a commit adds an e2e test whose name does not match the group's pattern
- **THEN** the `test` job runs it, without any change to the workflow or the Makefile
