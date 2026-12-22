# Proposal

## Why

The bench runs the real D3AA firmware, in closed loop with a plant, but it
checks nothing by itself: every test so far is a hand-written e2e case.
The aux colour chatter spike (`spike/aux-voltage-chatter/FINDINGS.md`)
showed that the bench can find a real, open upstream bug and verify its
fix. That only happens when the battery voltage is noisy and a rule
("at most one colour change a minute at constant voltage") is checked
against the trace. The project's goal is upstream quality
(`docs/initial-idea.md`, phase table revised in a11ed04). P3 turns that
one-off evidence into a suite that runs on every change, in GitHub
Actions, against the current upstream code. Each check must prove itself
by replaying a real bug.

## What Changes

- **Fork on current upstream, public.** `sil-host` is rebased onto the
  current upstream trunk, which includes upstream `4154e46` "fixed post-off
  flash on some d3aa-based lights". The fork goes to a public GitHub fork
  of `ToyKeeper/anduril` so that GitHub-hosted runners can fetch it. The
  gitea copy stays as a mirror. `anduril.lock` names the public URL and the
  new commit.
- **Seeded ADC noise.** The MCU model can add gaussian noise to every
  conversion, with a sigma in ADC steps and a seed given at start-up. Runs
  stay deterministic. A scenario file can ask for it in a new `env` block.
  Without the block nothing changes.
- **Battery sensing per board.** The battery channel reads through the
  board's sensing path (a divider on an ADC pin, or VDD), taken from a
  per-target table in the fork. The D3AA divider is no longer hard-wired
  for every avr32dd20 target.
- **Debug channels.** The firmware reports `dbg.state` (the name of the
  current UI state function, from a table generated at build time) and
  `dbg.level` (the current ramp level). No UI source changes.
- **Invariants.** These checks run on every trace of the suite:
  - Level 0 means no LED current.
  - Sleep means boost off and no LED current.
  - The power-off sequence keeps the output clamp held while the boost
    turns off. This is the rule behind 4154e46, declared in the light model.
  - Never stuck: from the end of every scenario, a fixed escape sequence
    reaches `off_state`.
  - Aux colour chatter: in scenarios that hold the true voltage constant
    under noise, the aux colour changes at most once per 60 s.
- **Golden traces for the D3AA.** A fixed set of scenarios with checked-in
  projected traces (clock, sleep and ADC churn removed, one state per time
  stamp). A behaviour change shows as a readable diff. Goldens are updated
  explicitly.
- **Known issues.** Violations of open upstream bugs are listed with a
  reason and a reference. They are reported as "known" and do not fail
  the run. An entry whose violation is gone fails the run, so that the
  list stays true.
- **Bug replays.** A replay pairs a scenario and a check with a patch from
  the fork (forward or reverse). The check must fail on the variant with
  the bug and hold on the other. P3 ships two:
  - the aux colour chatter canary (lock commit vs. lock commit plus the
    hysteresis fix)
  - the post-off flash (lock commit vs. lock commit with 4154e46 reverted)
- **`asil check`.** A new command runs the suite for a target: scenarios,
  invariants, goldens, known issues and replays. It writes a JSON verdict,
  JUnit XML, a Markdown summary and the NDJSON traces to an output
  directory. `--update-golden` rewrites the goldens.
- **`sil` workflow in GitHub Actions.** It runs on pushes and pull
  requests: Go and C unit tests, e2e, and `asil check` over a target
  matrix, with only the D3AA in P3. The output directory is uploaded as
  an artifact, and the Markdown summary becomes the job summary.
- **BREAKING (traces):** firmware traces gain `dbg.*` output frames, and
  the `chan` manifest gains two channels. Traces recorded before this
  change are not byte-identical to new ones.

## Capabilities

### New Capabilities

- `sil-invariants`: the trace checks (level zero, sleep, power-off
  sequence, never stuck, aux colour chatter), what they read and when they
  apply.
- `golden-traces`: the projection of a trace into a golden, comparison,
  diff reporting and explicit update.
- `bug-replays`: replay definitions (patch, scenario, check, which side
  has the bug), the patched builds and the pass rule.
- `sil-suite`: `asil check` for a target: suite manifest, known issues,
  the verdict and report files, and exit status.
- `sil-ci`: the GitHub Actions workflow: fetching the pinned fork and the
  DFP, the jobs, the target matrix, artifacts and the job summary.

### Modified Capabilities

- `host-firmware-build`: the lock file names a public fork URL; a build
  can apply a patch on top of the lock commit (for replays) and records
  it.
- `mcu-runtime`: battery sensing through the board's path from a
  per-target table, and seeded ADC noise.
- `sim-bus-lockstep`: the `dbg.state` and `dbg.level` output channels,
  and the scenario `env` block that sets the ADC noise.
- `asil-cli`: the command set gains `check`.
- `plant-library`: the light model can declare the aux RGB pins and an
  output clamp for the power-off sequence.

## Impact

- **Anduril fork** (`sil-host`):
  - rebased onto upstream trunk
  - new commits only in `arch/host/` and `bin/build-host.sh`: board
    sensing table, ADC noise, state name table, `dbg.*` reporting
  - pushed to a new public GitHub fork, which needs a maintainer
    checkpoint
  - the AVR hex stays byte-identical to upstream for the D3AA
- **anduril-sil:**
  - `anduril.lock` and `bin/build-fw.sh` (patched builds)
  - `internal/scenario` (`env` block)
  - new packages for invariants, goldens, replays and the suite runner
  - `internal/cli` (`check`)
  - `plant/lights/emisar-d3aa.toml` (`[aux]`, clamp)
  - a new `suite/` tree: manifests, scenarios, goldens, known issues,
    replays and patches
  - `.github/workflows/sil.yml`
  - existing e2e tests that compare whole traces need their references
    refreshed for `dbg.*`
- **Dependencies:** none new in Go. CI uses `actions/checkout`,
  `actions/setup-go`, `actions/cache` and `actions/upload-artifact`, and
  the fork's own `./make dfp` for the Microchip DFP.
- **Not in P3:**
  - other targets (P4 onwards)
  - noise inside the plant
  - aux LED load in the plant (hypothesis 2 of the spike)
  - the HTML report and the trace viewer (web UI, deferred)
  - the nightly upstream watchdog (P6)
  - the fuzzer (P7)
