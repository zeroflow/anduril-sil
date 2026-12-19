# Tasks

## 1. Fork on current upstream (D1)

- [x] 1.1 In the fork, fetch `ToyKeeper/anduril` and fast-forward `trunk` to upstream (`4154e46` or later). Tag the current `sil-host` tip `04a0c1b` as `sil-host-p2`. Verify that `git log trunk -1` shows the upstream head and that the tag resolves to `04a0c1b`.
- [x] 1.2 Rebase `sil-host` onto `trunk`. Resolve conflicts in their own commits, if any. Verify that `bin/build-fw.sh --test` passes, that `bin/check-avr-identical.sh hank/emisar-d3aa` passes, and that `make e2e` passes with `ANDURIL_DIR` pointing at the rebased tip, before the lock moves.
- [x] 1.3 Check the rebased branch and the tag for LAN addresses, hostnames and home paths in files and commit messages. Verify that the check (a grep over `git log -p trunk..sil-host`) is clean or that the findings are fixed.
- [ ] 1.4 **Checkpoint:** ask the user before pushing `sil-host` (force, after the rebase), `trunk` and the tag to gitea. Verify the push with `git ls-remote gitea`.
- [ ] 1.5 **Checkpoint:** the user creates the public GitHub fork of `ToyKeeper/anduril` (or approves `gh repo fork`). Then push `trunk`, `sil-host` and `sil-host-p2` to it. Verify that `git ls-remote https://github.com/<owner>/anduril.git` lists the three refs.

## 2. Fork: board table, ADC noise, debug channels (mcu-runtime, sim-bus-lockstep)

- [x] 2.1 Add `arch/host/boards.def` with lines for `hank/emisar-d3aa` and `hank/kr1aa` (D2). `build-host.sh` fails with the table path for a target without a line and passes `-DHOST_TARGET_NAME`. The avr32dd20 model takes the battery path from the entry (AIN divider, or VDD via VDDDIV10). Verify C unit tests: the D3AA reads 3.7 V within one step (unchanged), a synthetic VDD entry reads 3.7 V, and the build of an unlisted target fails naming the table.
- [x] 2.2 Add `--adc-noise SIGMA --seed N` (D3: splitmix64, Irwin-Hall in fixed point, one draw per accumulated sample, round and clamp per sample, no draw at sigma 0). Verify C unit tests: same seed gives the same sequence, sigma 0 gives results identical to no option, the sample mean and spread are within tolerance over 10 000 draws, and results are clamped at 0 and 4095.
- [x] 2.3 Generate `gen/host_dbg.c` from the preprocessed TU (state function definitions) and compile the firmware through the wrapper TU (D4). The runtime samples `host_dbg_state()`/`host_dbg_level()` at each time point and emits `dbg.state`/`dbg.level` on change, listed last in `chan`. Verify that `firmware.nm` still shows the TSan hook check passing, that a C unit test of the extractor covers static and non-static definitions and `#ifdef`'d-out states, and that the AVR hex check still passes.
- [x] 2.4 Document the board table, the noise options and the debug channels in `arch/host/README.md`. Verify that the documented `build-host.sh` and `anduril-host` invocations run as written.
- [ ] 2.5 **Checkpoint:** commit the fork work and ask before pushing `sil-host` to gitea and to the GitHub fork. Then set `anduril.lock` to the new commit and add `url = https://github.com/<owner>/anduril.git`. Verify that `bin/build-fw.sh hank/emisar-d3aa` builds and that the build record names the commit.

## 3. anduril-sil builds and scenarios (host-firmware-build, sim-bus-lockstep)

- [x] 3.1 `build-fw.sh`: read `url` from the lock (unused when a checkout is present, reported in the error otherwise). Add `--patch FILE [--reverse]`, applied with `patch -p1` to the exported tree, built into `build/<sha>/<target>+p<hash8>[-r]/`, with the patch hash and direction in the build record. Verify with a script test: a forward and a reverse patch build side by side with the plain build unchanged, and a non-applying patch fails, naming the rejected file, with no executable.
- [x] 3.2 Pass patch options through `internal/lifecycle` firmware resolution, for use by the suite. Verify a unit test of the argument mapping.
- [x] 3.3 Parse the scenario `env` block (`adc_noise_lsb` ≥ 0, `seed` a non-negative integer, unknown keys rejected) and map it to firmware arguments in `scenario.Run` and `asil run`. Verify the scenario unit tests for validation, and e2e: the same noisy scenario twice is byte-identical, it differs from the run without `env`, and `e2e/testdata/d3aa-click.json` is unchanged apart from the new `dbg.*` lines.
- [x] 3.4 Update the e2e tests and references affected by the new `dbg.*` channels. Add the `sim-bus-lockstep` scenario "State and level after a click" as an e2e test. Verify that `make e2e` passes.

## 4. Light model sections (plant-library)

- [x] 4.1 Add the optional `[aux]` (r/g/b with dir channel, out channel, bit) and `[clamp]` (ch, bit, level) sections to the loader and validation (`invalid_model` on bad channels or bits), and to `plant/README.md`. Fill them in `plant/lights/emisar-d3aa.toml` (PA3/PA2/PA0, PD4 high). Verify loader unit tests for valid, invalid and absent sections, and that the README table matches the loader.
- [x] 4.2 Factor the commanded LED current of `internal/plant` into a pure function usable without a running plant. Verify that the existing plant tests still pass and that a new unit test calls it on a register snapshot.

## 5. Invariants (sil-invariants)

- [x] 5.1 Create `internal/invariant`: the trace reader, the frame-boundary view, the write-order iteration, and the verdict type (`pass`, `fail` with time, channels and values, `not_applicable`). Verify unit tests on hand-written traces, including the frame collapse at one sim time.
- [x] 5.2 Implement level zero, sleep and power-off sequencing. Verify unit tests with passing and violating synthetic traces for each, including the 4154e46 ordering (clamp released before the boost goes low → fail) and `not_applicable` without a clamp.
- [x] 5.3 Implement aux colour decoding and the chatter check (60 s windows from 60 s, dark frames skipped). Verify unit tests, plus a test that replays the spike's recorded behaviour on a synthetic trace (several changes → fail, one change → pass).
- [x] 5.4 Implement never stuck on `dbg.state` after the escape sequence (the scenario-side sequence comes in 7.2). Verify unit tests for reaching `off_state` in time and for a stuck state naming the state.

## 6. Golden traces (golden-traces)

- [x] 6.1 Implement the projection (deny-list per MCU family, frame collapse, first-appearance order) and golden IO in the trace line format. Verify unit tests: no `reg.clkctrl_*`/`sleep`/`reg.adc0_*` lines, three changes at one time collapse to the last value, and the output is byte-stable.
- [x] 6.2 Implement the comparison and the mismatch report (differing channels, first 5 differing lines per side), `golden_missing`, and the update mode that reports the changed goldens. Verify unit tests for match, mismatch, missing, and update followed by match.

## 7. Suite runner and `asil check` (sil-suite, bug-replays, asil-cli)

- [x] 7.1 Define and load `suite/<target>/suite.toml` (scenarios, golden flag, extra checks, escape table), `suite/known-issues.toml` and `suite/replays/*.toml`, with validation (`no_suite`, `invalid_replay` naming the file and field). Verify loader unit tests.
- [x] 7.2 Implement `internal/suite`:
  - build the base firmware and run the scenarios in parallel, each with the escape sequence appended
  - check the invariants and goldens
  - match the known issues (`known`, `stale`)
  - build the patched variants and evaluate the replays (pass rule, `patch_failed`)
  - sort the results deterministically

  Verify unit tests with the fake firmware and scripted traces: known and stale, a replay blind to its bug fails, and a `patch_failed` replay does not stop the rest.
- [x] 7.3 Write `verdict.json`, `junit.xml` (one case per invariant × scenario, per golden, per replay), `summary.md` (counts, failures, known, changed goldens) and `traces/`. There are no wall times or absolute paths in any of them. Verify unit tests: the JUnit parses, the summary order is right, and two runs give identical files.
- [x] 7.4 Add `asil check` (`--target`, `--out` required, `--update-golden`, `--only`) and the error codes `checks_failed` and `no_suite`. Add it to help (ten commands). Verify the CLI unit tests for flags, `invalid_argument` without `--out`, and `TestRegistryMatchesCallSites`.

## 8. D3AA suite content and acceptance

- [ ] 8.1 Write the D3AA scenarios (D8 first set) and `suite.toml`. Add escape-table entries until never stuck holds on every scenario. Verify that `asil check --target hank/emisar-d3aa --out o` passes everything except the chatter scenario.
- [ ] 8.2 Build the chatter scenario: run a sweep with noise to find the green/cyan switching point under ADC noise, then hold the true vbat there for 190 s at sigma 2. If the lock commit does not chatter at sigma 2–4, switch the scenario to vbat jitter events (Risk 1) and record that in design.md. Verify that the chatter check fails on the lock commit with more than one change per 60 s window.
- [ ] 8.3 Cut `suite/patches/aux-hysteresis-048f504.patch` and `suite/patches/upstream-4154e46.patch` from the fork. Write the two replay files with references (spike FINDINGS, upstream commit). Verify that both replays pass in `asil check`: the canary is violated on the lock and holds with the patch; the post-off check holds on the lock and is violated with 4154e46 reversed.
- [ ] 8.4 Add the known issue for the chatter scenario (reason: open upstream bug, reference: the canary replay and fork branch `fix-aux-voltage-hysteresis`). Verify that `asil check` exits 0 with the chatter reported as `known`, and that removing the hysteresis fix from the replay does not affect the known-issue status.
- [ ] 8.5 Record the goldens with `--update-golden` and review them for readability: one click from off should be a few dozen lines. Verify that a second `asil check` matches every golden, and that a deliberate one-value ramp-table patch makes the matching golden fail with `reg.dac0_data` named.

## 9. GitHub Actions (sil-ci)

- [ ] 9.1 Write `.github/workflows/sil.yml` (D11):
  - triggers: push to `main`/`claude/main`, pull requests, `workflow_dispatch`
  - job `test`
  - job `sil` with the matrix `[hank/emisar-d3aa]`
  - fork checkout from the lock, DFP cache and `./make dfp`, `setup-go`
  - artifact `sil-<target>` with `if: always()`, and `summary.md` to `$GITHUB_STEP_SUMMARY`

  Verify that `actionlint` (or a YAML lint, if actionlint is unavailable) passes.
- [ ] 9.2 **Checkpoint:** push `claude/main` and run the workflow. Verify on the run page that both jobs pass, that the job summary shows the counts and the known chatter issue, and that the artifact holds `verdict.json` and the traces.
- [ ] 9.3 Check the failure path on a throwaway branch: a ramp-table patch through a lock pointing at a test commit, or a temporarily edited golden. Verify that the `sil` job fails, that the summary names the golden and channel, and that the artifact is still uploaded. Delete the branch afterwards.

## 10. Documentation and integration

- [ ] 10.1 Update `README.md`: `asil check`, the suite layout, how to add a scenario, golden, replay or known issue, the scenario `env` block, the `dbg.*` channels, the lock `url`, and the CI workflow. Verify that every README command runs as written.
- [ ] 10.2 Run the full local gate: `make test`, `make test-c`, `make e2e`, `asil check` twice with identical `verdict.json`, and `openspec validate p3-invariants-ci-d3aa --strict`. Verify that all pass.

## Workflow follow-up

- Archive the change after review; sync the specs.
- Open the PR `claude/main` → `main` when the user asks.
- Update memory: P3 done; P4 (`fireflies-lume-x1-attiny1616`) next.
