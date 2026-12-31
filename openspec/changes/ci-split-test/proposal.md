## Why

The CI job `test` takes 547 to 574 s on a normal runner and took 773 s on a slow one, above
the 660 s we allow. Each new light adds to it. Split approved by the user on 2026-12-31.

## What Changes

- The e2e tests outside the golden and comparison group run in two parts, the matrix job
  `e2e-rest`. `e2e-golden` keeps its tests.
- The parts take turns through the tests in source order. A new test or light spreads over both
  without a change to the workflow.
- The job `test` stays, now as the check at the end: every e2e job passed, and every
  e2e test ran exactly once.
- A small Go command, `cmd/e2epart`, chooses the tests, runs them and compares the lists.
- No change to tests, tolerances, goldens, scenarios, models, timeouts or lock files.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `sil-ci`: the requirement "Test jobs".

## Impact

`Makefile`, `.github/workflows/sil.yml`, `cmd/e2epart`, `internal/e2epart`, `README.md`. A run uses
more runner minutes: each part does the setup and builds the firmware it needs.
