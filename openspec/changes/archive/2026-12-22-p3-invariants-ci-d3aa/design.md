# Design

## Context

See proposal.md for the motivation. The requirements are in the new specs
`sil-invariants`, `golden-traces`, `bug-replays`, `sil-suite` and
`sil-ci`, and in the deltas to `host-firmware-build`, `mcu-runtime`,
`sim-bus-lockstep`, `asil-cli` and `plant-library`.

What exists today:

- **Fork.** `sil-host` (gitea only) is 5 commits on top of trunk `71fe301`
  (2026-10-26). Outside `arch/host/` it touches only `bin/build-host.sh`,
  `fsm/main.{c,h}` (hooks) and one line of `hw/hank/emisar-d3aa/hwdef.c`
  (`HOST_SPIN()` in `quick_volt_measurement`). Upstream trunk is at
  `4154e46` (2026-12-15), 32 commits further. `4154e46` itself changes
  `set_level_zero()` in the same `hwdef.c`, but in other lines.
- **Build.** `bin/build-fw.sh` exports the lock commit with `git archive`,
  copies the gitignored DFP from the checkout, and runs the fork's
  `bin/build-host.sh`. `asil` (`internal/lifecycle/firmware.go`) and the
  tests (`internal/fwtest`) call `build-fw.sh`. `build-host.sh` compiles
  `ui/anduril/anduril.c` as one TU into `firmware.o` and already runs `nm`
  on it.
- **MCU model.** `arch/host/mcu/avr32dd20.c`:
  - battery input: `code = 4096 * vbat * VBAT_DIVIDER / vref`, with
    `VBAT_DIVIDER` fixed to the D3AA's 100/430
  - accumulation: the result is `code * accum` (SAMPNUM)
  - outputs: changes are reported per register write; time points are
    counted in `runtime/time.c`
- **Traces.** A 13 s D3AA ramp trace has 1727 lines. 865 of them are
  `reg.clkctrl_mclkctrlb`, then `sleep` and ADC control. There is no UI
  state in the trace.
- **Spike.** `spike/aux-voltage-chatter/` decodes the passive aux colour
  from PORTA and counts colour changes. Chatter needed vbat noise with
  sigma of 5 mV or more (2 ADC steps); a sweep without noise switches
  exactly once.
- **CI.** Upstream's `compile.yml` installs the DFP with `./make dfp`
  (`bin/dfp-install.sh`), cached by that script's hash.

## Goals / Non-Goals

**Goals:**

- Every check is decided from a trace plus data files. Re-running a
  verdict needs no firmware.
- A check counts only once a replay of a real bug has proven it.
- Fork changes stay inside `arch/host/` and `bin/build-host.sh`; UI and
  FSM sources stay upstream's.
- Suite runs are deterministic: same commit, same files, same verdict and
  traces.

**Non-Goals:**

- Correct LED physics in invariants. The checks use the commanded current
  and the register state, not the plant.
- Golden traces with the plant. Plant tuning would churn them; the plant
  scenarios get invariants only.
- A general rule language. Invariants are Go code; targets give data.

## Decisions

### D1. Rebase `sil-host` onto upstream trunk; publish on a GitHub fork

The branch becomes a clean patch series on top of upstream:

1. Update the fork's `trunk` from `ToyKeeper/anduril` (`4154e46`).
2. Rebase the 5 `sil-host` commits onto it.
3. Tag the old tip (`04a0c1b`) as `sil-host-p2`, so that archived changes
   and old lock values stay resolvable.
4. Check that the AVR hex is byte-identical (`bin/check-avr-identical.sh`).
5. Create a public GitHub fork of `ToyKeeper/anduril` under the user's
   account and push `sil-host`, `trunk` and the tag there. gitea keeps a
   mirror.
6. `anduril.lock` gains `url = https://github.com/<owner>/anduril.git`.
   `repo =` stays as the local checkout.

Both pushes are maintainer checkpoints. Before the public push, the branch
is checked for LAN addresses and local paths in files and messages.

- **Rebase, not merge:** a series of a few commits on current upstream is
  what an upstream PR needs, and it keeps the history readable. A merge
  would carry the old base along forever.
- **Public fork, not patches in anduril-sil:** this is the user's
  decision. It is also where upstream PRs will come from.

### D2. Board table for battery sensing

The new file `arch/host/boards.def` holds X-macro lines:

    BOARD("hank/emisar-d3aa", AIN, 25, 100.0/430.0)
    BOARD("hank/kr1aa",       AIN, 25, 100.0/430.0)

`build-host.sh` checks that the target has a line, and fails with the
table's path otherwise. It passes `-DHOST_TARGET_NAME`. The MCU model
selects the entry by name at start-up. For kind `VDD`, a conversion of
the internal VDDDIV10 channel reads `vbat/10`.

P3 adds only the D3AA and the KR1AA, which share `hwdef`. The VDD path is
covered by a C unit test with a synthetic entry. Real VDD targets get
their lines in P4 (Lume X1 on attiny1616), from their `hwdef.h`.

- **In the fork, not in anduril-sil:** the sensing path is a fact about
  the board, next to `hwdef`. The host binary must be correct without
  anduril-sil, and `--plant none` runs have no light model to read.
- **Keyed by target name, not parsed from `hwdef.h`:** dividers live in
  comments, not in machine-readable defines.

### D3. ADC noise: integer gaussian, per accumulated sample

`--adc-noise SIGMA --seed N` on the firmware command line.

- **Generator:** splitmix64, seeded with N. The gaussian is Irwin-Hall:
  the sum of 12 uniforms in [0,1) minus 6, in fixed point, scaled by
  SIGMA. It needs only integer arithmetic, so results do not depend on
  libm or the platform.
- **Where it applies:** the model draws once per accumulated sample (the
  `code * accum` path becomes a sum of `accum` noisy codes). Each sample
  is rounded and clamped to 0..4095 before it is summed, as the hardware
  would.
- **Off:** SIGMA 0 or no option does no draw, so traces are byte-identical
  to today.
- The scenario `env` block maps to these arguments in
  `internal/scenario` (`Options.Args`). `asil up` does not get the option
  in P3.

**Alternative:** vbat jitter as scenario events, as in the spike. It
needs no fork change, but it is noise on the cell, not on the
measurement. It also splits every grant at each jitter event, which slows
long runs. It stays available as a fallback (see Risks).

### D4. Debug channels through a wrapper TU

`build-host.sh` preprocesses `anduril.c` (`gcc -E` with the same flags).
A small script extracts the state function definitions
(`uint8_t NAME_state(Event event, uint16_t arg)` and its variants) from
the preprocessed text. It generates `gen/host_dbg.c`, which holds:

- a table of `{ &NAME_state, "NAME_state" }`
- `host_dbg_state()`, which looks up `current_state`
- `host_dbg_level()`, which returns `actual_level`

The firmware object is then compiled from a wrapper
`#include "ui/anduril/anduril.c"` followed by
`#include "gen/host_dbg.c"`. That way, static state functions are
visible, and only states that are compiled in are listed. The runtime
samples both values at every time point and emits `dbg.state` and
`dbg.level` on change. They are appended to the `chan` manifest after the
register channels.

- **Preprocessed source, not `nm`:** `nm` sees static functions only as
  local symbols, which the runtime cannot reference by name.
  Preprocessing also respects `#ifdef`s.
- **Sampling at time points:** state changes happen in code between time
  points, which takes zero sim time. Sampling at the next time point
  therefore gives the exact sim time. It also needs no hook in FSM code.

### D5. Invariants in Go over a parsed trace

A new package `internal/invariant` provides:

- a trace reader
- a frame-boundary state view: all channels after the last change at each
  sim time
- the light model's commanded current as a pure function, factored out of
  `internal/plant`

Each invariant is a function from trace, light model and scenario
metadata to a verdict (`pass`, `fail` with the first violation, or
`not_applicable`).

- **Power-off sequencing** walks events in write order, not frames. Its
  whole point is ordering at one sim time.
- **Aux colour decoding** uses the light model's `[aux]` pins, as in the
  spike's `analyze.py`.
- **Never stuck** reads `dbg.state` after the escape sequence (D8).
- **Sleep:** the boost enable and the commanded current are checked. The
  ADC is not: whether the D3AA firmware leaves the ADC running during
  standby voltage measurement has not been checked yet, and an
  unconfirmed rule would only produce noise.

### D6. Light model extensions

`plant/lights/emisar-d3aa.toml` gets two sections:

    [aux]
    r = { ch = "reg.porta_dir", out = "reg.porta_out", bit = 3 }
    g = { ch = "reg.porta_dir", out = "reg.porta_out", bit = 2 }
    b = { ch = "reg.porta_dir", out = "reg.porta_out", bit = 0 }

    [clamp]
    pin = { ch = "reg.portd_out", bit = 4, level = 1 }

`[enable].in_nfet` stays: it says when current can flow. `[clamp]` says
which pin forces the output to zero during switching. Both are optional.
Unknown keys still fail (`invalid_model`).

### D7. Golden projection

The projection rules are a deny-list per MCU family:

- `reg.clkctrl_*`
- `sleep`
- `reg.adc0_*`
- `reg.vref_adc0ref`

After that, the projection collapses frames: one line per channel per
sim time, with the last value, in the order of the channels' first
appearance at that sim time. Goldens use the trace line format, so the
same tools read them.

- **Mismatch report:** a per-channel comparison lists the channels whose
  change sequences differ, then the first 5 differing lines of each side.
  No general diff algorithm is needed for that.
- **Golden scenarios run with `--plant none`.**
- **Size (apply, task 8.5):** one click on is about 60 lines, as
  expected, but a golden holds 350 to 1000 lines. Anduril's fades write
  every level: the boot sequence (about 340 lines, in every golden) and
  the smooth power-off fade (about 270 lines) each step `reg.dac0_data`,
  `dbg.level` and the aux PWM compares per level. The projection keeps
  them: a fade passes through ramp-table entries that steady levels never
  use, and a one-value ramp-table change shows up in the boot fade.
  Readability comes from the mismatch report, not from reading the file.

### D8. Suite layout and manifest

    suite/
      hank/emisar-d3aa/
        suite.toml          # scenarios, golden flag, extra checks, escape table
        scenarios/*.json
        golden/*.ndjson
      known-issues.toml
      replays/*.toml
      patches/*.patch

The scenarios are data and can be extended without code. The first set
covers:

- boot
- one click on and off
- ramp up and down by hold
- 2C turbo
- 3C battcheck
- 4C lockout with momentary moon
- the aux config (7C)
- the chatter scenario (lockout, constant true vbat, `env` noise, 190 s)
- the existing plant scenarios (LVP, thermal), with invariants only

The escape table maps a state to an action:

- default: `1C`
- `lockout_state`: `4C`
- any state not listed: wait 5 s, then `1C`

There are up to 5 rounds with a 2 s wait between them. Apply may add
entries when a scenario reveals a state that needs one. That is a data
change.

### D9. Patched builds and replays

`build-fw.sh` gains `--patch FILE [--reverse]`. It applies the patch with
`patch -p1` (or `-R`) to the exported tree. The spike showed that
`git apply` refuses inside the anduril-sil work tree. The output goes to
`build/<sha>/<target>+p<hash8>[-r]/`, and the build record names the
patch hash and the direction.

The replay files are:

- `aux-chatter-canary.toml`: patch `aux-hysteresis-048f504.patch`
  forward, bug on the lock commit, chatter invariant
- `post-off-flash-4154e46.toml`: patch `upstream-4154e46.patch` reverse,
  bug on the patched build, power-off invariant, the one-click scenario

The patch files are cut from the fork (`git diff A B -- <paths>`). They
are stored in anduril-sil, so replays never depend on a branch staying
reachable.

### D10. `asil check`

`asil check` lives in `internal/cli`, with a runner package
`internal/suite`. It works in this order:

1. Build the base firmware.
2. Run every scenario with the escape sequence appended.
3. Check the invariants and goldens.
4. Apply the known issues.
5. Build the patched variants and run the replays.

Then it writes the report files. Scenarios run in parallel, bounded by
the CPU count. The results are sorted by name, and no report holds wall
times or absolute paths, so the files are byte-stable. stdout holds the
counts, or a `checks_failed` error with the counts in its detail. Two new
error codes join the registry: `checks_failed` and `no_suite`.

### D11. Workflow

`.github/workflows/sil.yml`:

- **job `test`:** `go vet`, Go unit tests, `make test-c`, `make e2e`
- **job `sil`:** matrix `target: [hank/emisar-d3aa]`; `asil check`
- **shared steps:**
  - read `url` and `commit` from `anduril.lock`
  - `actions/checkout` the fork into `anduril/` at that commit
  - restore the DFP cache (key: hash of `anduril/bin/dfp-install.sh`),
    or run `./make dfp` in `anduril/`
  - `actions/setup-go` from `go.mod`
  - `ANDURIL_DIR=$PWD/anduril`
- `sil` uploads `sil-out/` with `if: always()` as `sil-<target with / as
  ->`, and appends `summary.md` to `$GITHUB_STEP_SUMMARY`.
- Runner `ubuntu-26.04`, as upstream uses.

## Risks / Trade-offs

- **[Per-conversion ADC noise does not reproduce the chatter the way vbat
  jitter did]** The lowpass may average it differently. → The canary
  replay is the acceptance test. If it does not separate base and fix at
  sigma 2–4, the chatter scenario falls back to vbat jitter events. The
  ADC noise stays as the general mechanism, and design.md is updated.

  **Outcome (apply, task 8.2):** the risk occurred. Held at the
  switching point (3.653–3.656 V) for 190 s, the lock commit shows 0
  colour changes at sigma 2, 3 and 4 LSB (about 1.3 mV of cell voltage
  per LSB), seeds 1 and 2. It chatters only from about sigma 16 LSB
  (about 21 mV per sample), which no real ADC has: the accumulated
  samples and the firmware's lowpass average white per-sample noise
  away. Low-frequency variation of the true cell voltage does reach the
  colour. The chatter scenario therefore drives vbat with seeded jitter
  events (20 mV, a new value every 1 s, seed 1, around 3.659 V; the
  spike's strongest case, 14 changes in the worst window on the lock
  commit, as in the spike). For the P7 fuzzer this means that
  environment noise has to include slow vbat variation; ADC noise alone
  is not enough.
- **[Rebase conflicts or a changed AVR hex]** → 5 small commits in
  disjoint lines; `check-avr-identical.sh` gates the result. Any conflict
  is resolved in the fork with its own commit message.
- **[Public fork exposes metadata]** Commit author lines and messages
  become public. → A LAN and path check runs before the push, and the
  push is a maintainer checkpoint.
- **[The power-off rule is derived from a single fix]** → It is declared
  per light model only, and a replay proves it.
- **[Reverse patch rot]** `upstream-4154e46.patch` stops applying when
  upstream edits `set_level_zero()` again. → `patch_failed` makes this
  loud, and the patch is re-cut against the new lock.
- **[State extraction misses a state]** For example, one defined through
  a macro. → `dbg.state` reports `unknown`. A unit test asserts that the
  states the D3AA scenarios visit are all named.
- **[Golden churn on every lock bump]** → This is intended: the diff is
  the review. `--update-golden` plus the summary keeps the bump to one
  command.
- **[CI time: three firmware builds per target]** → Each build is
  cached by commit and patch hash within the job. It is acceptable for one
  target. P6 will need to revisit build caching.

## Migration Plan

1. Fork: update trunk, rebase, tag, check AVR identity. Push to gitea
   (checkpoint).
2. GitHub fork: created by the user; push (checkpoint).
3. Fork commits for the board table, ADC noise and `dbg.*`. Lock bump.
4. anduril-sil: patched builds, scenario `env`, light model sections,
   invariants, goldens, replays, known issues, `asil check`.
5. Record the goldens. The canary and post-off replays must pass.
6. Workflow; first run on `claude/main`.

**Rollback:** set `anduril.lock` back to `04a0c1b` (tag `sil-host-p2`)
and remove the workflow. The suite files are inert without
`asil check`.

## Open Questions

- The exact scenario list beyond the first set in D8. It is data and can
  grow during apply without changing specs or tasks.
- Whether the D3AA firmware leaves the ADC running in standby. If it does
  not, the sleep invariant can include the ADC in a later change.
