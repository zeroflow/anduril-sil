# Spec Delta

## ADDED Requirements

### Requirement: Browser tests of the web page

A `uitest` job SHALL run the browser tests of the web page with the browser of the runner image, and SHALL NOT wait
for the emulator. A missing browser SHALL fail the job. The `test` job SHALL fail unless `uitest` succeeded.

#### Scenario: No browser

- **WHEN** the runner image has no Chrome
- **THEN** the `uitest` job and the `test` job are red, not skipped

#### Scenario: A browser test fails

- **WHEN** a browser test fails
- **THEN** the `uitest` job and the `test` job are red
