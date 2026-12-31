## Why

Since `test` is split, `e2e-golden` is the longest CI job: 411 to 558 s, and once 688 s, above the
660 s we allow. Each new light adds two tests to it. The two parts of `e2e-rest` are also uneven
(287 to 407 s against 363 to 533 s): by chance, the source order puts all slow
`…Measured` tests in the second part. Split approved by the user on 2026-12-31.

## What Changes

- `e2e-golden` runs in two parts, like `e2e-rest`.
- The parts of both groups take turns through the tests ordered by kind, the last word of the
  name, instead of in source order. Tests of one kind take about as long for each light.
- The job `test` stays the check at the end, over all four parts.
- No change to tests, tolerances, goldens, scenarios, models, timeouts or lock files.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `sil-ci`: the requirement "Test jobs".

## Impact

`Makefile`, `.github/workflows/sil.yml`, `cmd/e2epart`, `internal/e2epart`, `README.md`. One more job
per run, with its own setup and firmware builds.
