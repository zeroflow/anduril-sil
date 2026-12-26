## Why

The end-to-end tests take 338 to 625 s on GitHub runners and decide how long
a workflow run lasts. About half of that time is five tests: the golden and
the comparison tests.

## What Changes

- A new CI job `e2e-golden` runs the e2e tests whose names end in `Goldens`
  or `Compare`. The `test` job runs all others.
- New make targets `e2e-golden` and `e2e-rest`; `make e2e` still runs
  everything.
- No change to tests, tolerances, goldens or scenarios.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `sil-ci`: the requirement "Test job" becomes "Test jobs" and describes two jobs.

## Impact

`Makefile`, `.github/workflows/sil.yml`, `README.md`. A run uses more runner
minutes, because both jobs do the setup and build the firmware they share.
