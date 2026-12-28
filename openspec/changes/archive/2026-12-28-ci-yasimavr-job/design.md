## Context

`test` decides how long a run lasts. It waits now, so the total may get worse although
each job gets shorter. That is measured, cold and warm, before the merge.

## Decisions

- **Artifact of the run, not the cache, between the jobs.** A cache entry can be missing,
  belong to another branch, or fail to be saved, and pull requests from forks have fewer
  rights. An artifact belongs to the run. The cache only saves the build between runs, and a
  failure to save it is ignored.
- **One name for the build.** `backend/yasimavr/build.sh --key` prints it: lock commit and a
  hash of patches, package list, build script, Python and compiler version. The cache key,
  the directory and the check in every job use it. A build of another name is never used:
  the job then builds its own and shows a warning. This can happen when two jobs of a run get
  different runner images.
- **Red, not skipped.** GitHub skips jobs whose needed job failed. The waiting jobs therefore
  run with `!cancelled()`, and their setup fails with a message when `yasimavr` did not succeed.
- **What does not need yasimavr does not wait:** `unit` and `sil-host`. Without the unit
  tests, 18 to 34 s, `test` makes up for the wait when the cache is warm.
- **A packed tar file,** because artifacts keep neither symbolic links nor file modes.
- **The build uses all cores.** With one core, the first cold run was not faster in
  total: `test` waited 118 s for the build and saved about 100 s. setuptools compiles one
  file after another; `build.sh` puts a parallel version in front of yasimavr's `setup.py`.
  On four cores 40 s instead of 74 s, with the same machine code in all libraries.
- **YAML anchor** for the steps that `sil-host` and `sil` share.

## Risks / Trade-offs

- Two more jobs per run → they are short.
- When the cache is cold, `test` waits as long as it used to build → measured below.

## Measured, cold cache

Seconds. "Begins" is when the e2e tests of `test` begin, counted from the start of the run.

| | before | one core | all cores |
|---|---|---|---|
| Runs | 4 | 1 | 3 |
| `yasimavr` | – | 118 | 64–69 |
| `sil` D4S | 214–329 | 203 | 182–218 |
| `test` begins | 48–280 | 166 | 98–142 |
| Whole run | 510–839 | 718 | 573–622 |

The high ends are runs whose jobs had to wait for a free runner.

## Measured, warm cache

| | before | after |
|---|---|---|
| Runs | 6 | 7 |
| `test` begins, runs without a queue | 60–66 | 45–54 |
| `e2e-golden` begins, the same runs | 26–38 | 43–46 |
| Whole run | 478–650, mean 590 | 477–746, mean 576 |

Three runs of each kind were started one at a time and in turn: 545, 583, 646 before and
489, 494, 663 after. The tests in `test` take 380 to 615 s depending on the runner, much
more than the change saves. So a warm run is not slower; that it is faster is not proven.
