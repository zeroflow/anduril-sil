## Why

After a change of a yasimavr patch, up to ten CI jobs each build the same emulator,
about 100 s per job. The `sil` entry of the D4S once took 329 s that way, above the
300 s we allow. Approved by the user on 2026-12-28.

## What Changes

- A new CI job `yasimavr` builds the emulator once per run, or takes it from the cache.
  The jobs that run an AVR image in yasimavr wait for it.
- The Go and C unit tests move from `test` to a new job `unit`, and the two suites on the
  host build to `sil-host` (shown as `sil (...)` as before). They do not wait.
- The build compiles on all cores.
- The build is also keyed to the compiler version, not only to the Python version.
- No change to tests, scenarios, comparisons, tolerances or goldens.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `sil-ci`: the emulator build, and which job runs what.

## Impact

`.github/workflows/sil.yml`, `.github/actions/setup/action.yml`,
`backend/yasimavr/build.sh` (`--key`, `--emulator`), `README.md`.
Existing cache entries of yasimavr no longer fit; they stay and expire.
