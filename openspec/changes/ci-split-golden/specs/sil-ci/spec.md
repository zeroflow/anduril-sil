## MODIFIED Requirements

### Requirement: Test jobs

A `unit` job SHALL run the Go unit tests and the fork's C unit tests. A matrix job
`e2e-golden` SHALL run the e2e tests of the golden and comparison group, and a matrix job
`e2e-rest` all other e2e tests, both in parts. A rule SHALL decide which part runs a test, not a
list of names, and it SHALL spread the tests of one kind over the parts. A `test` job
SHALL fail unless all these e2e jobs succeeded and every e2e test of the package ran in
exactly one of them. Any failure SHALL fail its job.

#### Scenario: Unit test failure

- **WHEN** a Go unit test fails
- **THEN** the `unit` job fails and the workflow run is marked failed

#### Scenario: New e2e test

- **WHEN** a commit adds an e2e test
- **THEN** exactly one part of `e2e-golden` or `e2e-rest` runs it, depending on whether its name matches the group's pattern, without any change to the workflow or the Makefile

#### Scenario: New light

- **WHEN** a commit adds the tests of a new light, one of each kind
- **THEN** no part gets more than one test more than another part of its group

#### Scenario: Parts do not fit together

- **WHEN** a part is missing from the matrix, or the entries name different numbers of parts
- **THEN** the `test` job fails and names each test that ran in no job or in more than one

#### Scenario: An e2e job fails or is skipped

- **WHEN** one part of `e2e-golden` or `e2e-rest` does not succeed
- **THEN** the `test` job is red, not skipped
