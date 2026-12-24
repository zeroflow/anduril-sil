# anduril-sil

A software-in-the-loop (SiL) test bench for the Anduril flashlight
firmware. It runs the real, unmodified Anduril UI and FSM sources for a
target as an x86-64 Linux program against a simulated MCU, and drives it
from Go in deterministic virtual time. A scenario of button presses,
battery voltage and temperature runs in milliseconds and gives the same
trace every time. Two targets have a suite and a plant model: the Emisar
D3AA (`hank/emisar-d3aa`, avr32dd20) and the FireflyLite X4 Stellar
(`fireflies/lume-x1/attiny1616`, model 0461). The plant closes the loop: the
LED current the firmware commands drains a simulated cell and heats the
light, and the firmware reads back the sagging voltage and the rising
temperature.

Three parts:

- **Host firmware.** The Anduril fork (branch `sil-host`) adds `arch/host/`:
  libc stand-ins, a build-time device header rewrite, and a simulated
  avr32dd20 or attiny1616 (time, clocks, PIT, ADC, pin interrupts, sleep, per-write
  register side effects). `bin/build-fw.sh` builds a target from the fork
  commit pinned in `anduril.lock`. The AVR build stays byte-identical.
- **Sim-bus.** One NDJSON frame per line over a Unix socket, in lockstep:
  the simulator grants sim time with `run`, the firmware runs exactly that
  far, reports its output changes with their sim times, and answers `done`.
  The contract is [`protocol/PROTOCOL.md`](protocol/PROTOCOL.md).
- **Go side.** `internal/bus` (codec and lockstep session), the plant
  (`internal/plant`, models in [`plant/`](plant/README.md)), the `asil`
  command line (`cmd/asil`), and the e2e tests in `e2e/`.

Background: [`docs/initial-idea.md`](docs/initial-idea.md). The changes that
built this are under `openspec/changes/` (P1 host firmware and `asil`, P2
plant, P3 suite and CI, P4 attiny1616 and the X4 Stellar).

## Prerequisites

- Linux x86-64 with gcc 14 (TSan instrumentation and UBSan), Python 3 and
  Go 1.27.
- The Anduril fork checkout at `~/anduril-fork` (or set `ANDURIL_DIR`) with
  the commit from `anduril.lock`, and the gitignored DFPs in
  `arch/dfp/avrdd/` (D3AA) and `arch/dfp/attiny1616/` (X4 Stellar); copy
  them from a checkout that ran `./make dfp`.
- For `make check-avr` only: Docker and the image `anduril-build:latest`
  (avr-gcc 14).

## Commands

| Command | What it does |
|---|---|
| `make asil` | Build the `asil` command line into `build/asil`. |
| `make fw` | Build the host firmware for `TARGET` (default `hank/emisar-d3aa`) into `build/<sha>/<target>/anduril-host`, with a `build-record.txt` naming the commit and target. Skipped when up to date. |
| `make fw-ubsan` | The same with UBSan (abort on the first report), into `build/<sha>/<target>-ubsan/`. |
| `make test-c` | The fork's C unit tests (runtime under ASan+UBSan) and the C codec test against `protocol/vectors/frames.tsv`, on the pinned commit. |
| `make test` | `go vet` and the Go unit tests: codec vectors, the lockstep session and the scenario driver against the fork's fake test firmware. |
| `make e2e` | End-to-end scenarios against the real D3AA and 0461 firmware. |
| `make check-avr` | Build `TARGET` with avr-gcc from the fork's `trunk` branch (upstream) and from the lock commit, and compare the hex files byte for byte. |

The build reads the fork only through `git archive` of the pinned commit:
it never changes the checkout's working tree, index or branch. To test a
new fork commit, put its hash into `anduril.lock`. The lock's `url` line
names the public fork that holds the commit; CI checks it out from there,
and build errors name it when the local checkout lacks the commit.
`bin/build-fw.sh TARGET --patch FILE [--reverse]` builds the lock commit
with a patch applied (`patch -p1`), into `build/<sha>/<target>+p<hash>/`;
the suite's bug replays use it.

The firmware's own command line (`--bus`, `--eeprom`, `--wall-limit`,
`--test-no-adc`) is documented in the fork's `arch/host/README.md`.

## asil

`asil` runs simulated lights as named, long-lived instances and drives
them from the command line. Every command prints exactly one JSON value on
stdout (`watch` prints NDJSON lines) and exits 0 on success, 1 when the
request was wrong or the instance is not in a state to serve it, and 2 on an
infrastructure failure. An error is `{"error":{"code":...,"message":...,"detail":...}}`
on stdout plus one line on stderr; `--quiet` keeps stderr empty on success.

```sh
make asil
build/asil up demo --manual --battery nimh-aa   # build hank/emisar-d3aa, boot it with the plant
build/asil status demo
build/asil watch demo --kind in,out > build/demo.ndjson &   # follows until down
build/asil step 8s                   # manual time: advance 8 s of sim time
build/asil press 1C                  # one click: the main LED turns on
build/asil set ambient=35            # the plant's surroundings, in C
build/asil press 1H --hold 2000      # a held press of 2 s: ramp up
build/asil step 60s                  # the cell drains, the light heats up
build/asil status demo               # "plant": lumens, vbat, soc, temperatures
build/asil down demo
build/asil up fixed --manual --plant none --vbat 3.2   # no plant: vbat and temp by hand
build/asil set vbat=3.0 temp=45
build/asil list
build/asil down fixed
build/asil run e2e/testdata/d3aa-click.json --trace build/click.ndjson
```

| Command | What it does |
|---|---|
| `up NAME` | Resolve the firmware (build `--target`, default `hank/emisar-d3aa`, or use `--fw BINARY`), start the supervisor and return after the firmware's handshake. Flags: `--manual`, `--speed`, `--fresh-eeprom`, `--wall-limit` (10s); `--plant auto\|on\|none` (below); with the plant `--battery` (the light's default cell), `--soc` (0–1, default 1) and `--ambient` (−40–60 C, default 25); without it `--vbat` (3.7) and `--temp` (25). |
| `down [NAME]` | Stop the instance; `stopped:false` when it was not running. |
| `status [NAME]` | Phase (`starting`, `ready`, `halted`, `stopping`), sim time, inputs, last outputs, boots, the last firmware end, real-time lag, and `plant` (light, battery, ambient and the last `plant.*` values; `null` without a plant). |
| `list` | The live instances. |
| `set CH=V...` | Set `button` (0/1), and without a plant `vbat` (0–10 V) and `temp` (−40–150 C), with one `ambient` (−40–60 C), at one sim time. The other mode's channels fail with `wrong_mode`. |
| `press SEQ` | Press the button in click notation (below). |
| `step DURATION` | Manual mode only: advance sim time by a Go duration (`100ms`, `8s`). |
| `watch [NAME]` | A `snapshot` line, then one line per event (`in`, `out`, `boot`, `end`, `phase`), then a `stopped` line. `--kind in,out`, `--ch PATTERN` (shell pattern), `--count N`. |
| `check` | Run a target's suite (below): `--target` (default `hank/emisar-d3aa`), `--out DIR` (required), `--update-golden`, `--only NAME` (one scenario with its replays, or one replay). Exits 0 when every check passes or is a known issue, else 1 with `checks_failed`; a target without a suite fails with `no_suite`. |
| `run SCENARIO --trace FILE` | Run a scenario file without an instance and write the NDJSON trace (the replacement of the former `cmd/asil-drive`). Flags: `--target`, `--fw`, `--grant-us`, `--eeprom`, `--test-no-adc`; the firmware's stderr goes to `FILE.stderr`. An end other than `bye` exits 1 with `firmware_ended`. |

**Which instance.** An instance command takes the name as a positional
argument where it has one, or as `-i/--instance`; otherwise
`$ASIL_INSTANCE`; otherwise the only live instance. With none or several
it fails with `instance_ambiguous` and lists the candidates.

**Time modes.** By default an instance runs in real time, paced in 10 ms
ticks at `--speed` (0.01 to 1000) times wall-clock speed; outputs keep their
exact sim times. When the host falls more than 2 s behind, the instance
skips ahead and reports it in `status` as `skipped_us`; `lag_us` is the
current lag. With `--manual`, sim time moves only on `step` and `press`, and
the same commands give the same events every time.

**Click notation.** `NC` is N clicks, `NH` is N−1 clicks and then a held
press, with N from 1 to 20. A click holds the button for `--press` (60ms),
clicks are `--gap` (120ms) apart, and the hold of `NH` lasts `--hold`
(500ms); each takes a Go duration or a number of milliseconds. `press`
returns after the last release; in manual mode it advances sim time to it.
A second `press` during one in progress fails with `button_busy`.

**Instance files.** Per instance, `$XDG_STATE_HOME/asil/NAME/` (default
`~/.local/state/asil/NAME/`) keeps what survives `down`: `eeprom.bin` and
`identity.json` (the target the EEPROM belongs to; `up` with another target
fails with `target_mismatch` unless `--fresh-eeprom`).
`$XDG_RUNTIME_DIR/asil/NAME/` (default `/tmp/asil-$UID/NAME/`) holds the
running instance: `api.sock` (the supervisor's HTTP API, mode 0600),
`run.json`, `spec.json`, `build.log`, `serve.log` and `firmware.log`. It is
removed on `down`.

**Finding the repo.** `up` and `run` build firmware with this repo's
`bin/build-fw.sh`. The repo is `$ASIL_REPO` if set, else the first directory
with `anduril.lock` and `go.mod` above the working directory, else above
the `asil` executable.

## Scenario files and debug channels

A scenario file (`asil run`, the suite) sets the inputs at t = 0
(`initial`), changes them at given sim times (`events`, `t_ms`), and ends
at `end_ms`. Two optional blocks:

- `"plant": {...}` runs the plant (below).
- `"env": {"adc_noise_lsb": 2, "seed": 1}` adds seeded gaussian noise to
  every ADC sample: sigma in LSB (0 to 1000), seed an integer. The same
  seed gives the same trace. Realistic ADC noise (2 to 4 LSB) is averaged
  away by the firmware; slow variation of the cell voltage is better
  modelled with `vbat` events (the suite's `aux-chatter` scenario does).

Next to the registers, the host firmware reports two debug channels,
sampled at the start of every step:

- `dbg.state`: the name of the current UI state function (`off_state`,
  `steady_state`, `lockout_state`, ...), a string channel: trace lines carry
  `"s"` instead of `"v"`. The names come from a table generated at build
  time from the preprocessed sources; the UI code is unchanged.
- `dbg.level`: the current ramp level (`actual_level`, 0 when off).

## Suite (`asil check`)

`asil check` runs everything the bench checks for a target and writes the
results to `--out`:

```sh
make asil
build/asil check --out build/sil-out                    # the D3AA suite
build/asil check --target fireflies/lume-x1/attiny1616 --out build/sil-x4   # the X4 Stellar suite
build/asil check --out build/sil-out --only on-off      # one scenario and its replays
build/asil check --out build/sil-out --update-golden    # rewrite differing goldens
```

1. Build the target's firmware from the lock.
2. Run every scenario of `suite/<target>/suite.toml`. After a scenario's
   end, the runner clicks out of the state it ended in until `dbg.state` is
   `off_state`: a state listed in the manifest's `[escape]` table gets its
   action; another state first gets 5 s without input (it may be passing,
   like the power-off fade), then the default action (`1C`).
3. Check the invariants on every trace: `level_zero` (`dbg.level` 0 means
   no commanded LED current), `sleep_off` (boost off and no current in
   standby and power-down), `power_off` (the enable pins drop only while
   the output clamp holds), `never_stuck` (back in `off_state` within 30 s
   after the scenario), `aux_chatter` on scenarios marked `chatter`
   (at most one aux colour change per 60 s window from 60 s on), and
   `sleep_voltage` on scenarios marked `sleep_voltage` (the aux colour
   changes within 10 s of every scripted `vbat` step).
4. Compare the goldens of the scenarios marked `golden`.
5. Apply the known issues and run the bug replays.

The output directory holds `verdict.json` (every check), `junit.xml` (one
test case per check), `summary.md` (counts, failures with the differing
golden channels, known issues, replays) and `traces/` (the NDJSON trace of
every scenario, escape included). Two runs on the same lock give identical
files.

Layout:

```
suite/
  hank/emisar-d3aa/
    suite.toml          # scenarios with their flags, escape table
    scenarios/*.json    # scenario files (format above)
    golden/*.ndjson     # projected traces of the golden scenarios
  fireflies/lume-x1/attiny1616/   # the same for the X4 Stellar
  known-issues.toml     # expected violations on the lock commit
  replays/*.toml        # bug replays
  patches/*.patch       # the patches the replays apply
```

How to add:

- **A scenario:** put `scenarios/NAME.json` in the target's directory and a
  `[[scenario]]` entry with `name = "NAME"` into `suite.toml`. If the run
  ends in a state that 5 s and `1C` do not leave, add it to `[escape]`.
- **A golden:** set `golden = true` on the entry and run `asil check
  --update-golden`; review the new file under `golden/` and commit it. A
  golden holds the trace without clock and ADC registers and `sleep`, one
  line per channel per sim time. Scenarios with a plant have no golden.
  After a lock bump, `--update-golden` plus `git diff suite/` is the
  review of what changed.
- **A replay:** cut the fix (or the bug) as a patch from the fork, for
  example `git -C ~/anduril-fork diff A B -- ui/ > suite/patches/NAME.patch`,
  and write `suite/replays/NAME.toml` with `target`, `scenario`,
  `invariant`, `patch`, `direction` (`forward` or `reverse`), `bug` (`lock`
  or `patched`: the build that has the bug) and `reference`. The replay
  passes only if the invariant is violated on the build with the bug and
  holds on the other. A patch that no longer applies fails the replay with
  `patch_failed` and leaves the rest of the suite running.
- **A known issue:** an `[[issue]]` in `suite/known-issues.toml` with
  `target`, `scenario`, `invariant`, `reason` and `reference`. A matching
  violation is reported as `known` and does not fail the suite. When it no
  longer occurs, the entry is `stale` and fails the suite until it is
  removed.

The D3AA suite has two replays: `aux-chatter-canary` (the open aux colour
chatter, with the hysteresis fix from fork branch
`fix-aux-voltage-hysteresis`; also the one known issue) and
`post-off-flash-4154e46` (upstream's post-off flash fix, reversed). The X4
Stellar suite has `x1-aux-chatter-canary` (the same bug and known issue on
0461) and `x1-sleep-voltage` (battery voltage no longer measured during
sleep; a re-creation in current sources of the bug that upstream fixed in
`aa4c627`).

[`docs/hardware-checks/x4-stellar.md`](docs/hardware-checks/x4-stellar.md)
lists bench predictions to compare with a real X4 Stellar.

## CI

`.github/workflows/sil.yml` runs on every push and pull request. Both jobs
check out the fork commit from the lock's `url` into `anduril/`, restore or
install the Atmel DFP, and set `ANDURIL_DIR`
(`.github/actions/setup`).

- `test`: `make test`, `make test-c`, `make e2e`.
- `sil`: `asil check` for every target of the matrix
  (`hank/emisar-d3aa` and `fireflies/lume-x1/attiny1616`). The reports are uploaded as the artifact
  `sil-<target with / as ->` and `summary.md` becomes the job summary, also
  when checks fail.

## Plant

`up` runs the plant when the target has a light model in `plant/lights/`
(`--plant auto`, the default); `--plant on` fails with `no_light_model`
without one, and `--plant none` turns it off. **Breaking for scripts from
before the plant:** `asil up` of a D3AA instance without flags now starts
with the plant, so `vbat` and `temp` come from it; pass `--plant none` to
set them by hand. `--target fake` has no light model and runs without one.

Every 10 ms of sim time the plant takes the firmware's output changes of
that tick (DAC code, reference, the range and enable pins), computes the
commanded LED current, solves the boost, cell and LEDs for it, integrates
charge and heat, and sets `vbat` and `temp` for the next tick. It emits its
state as `out` events on the `plant.*` channels, only on change:
`plant.i_led_cmd` and `plant.i_led` (mA), `plant.lumens`, `plant.vbat` (V),
`plant.i_bat` (mA), `plant.soc` (0–1), `plant.t_head` and `plant.t_driver`
(C). `watch --ch 'plant.*'` follows them.

Lights, LEDs and cells are TOML files under [`plant/`](plant/README.md),
read when an instance starts: a new cell is one new file, no rebuild.
`--battery` takes a file name from `plant/batteries/` that the light
accepts (`battery_incompatible` otherwise). A scenario file takes the same
choice as an optional block, `"plant": {"battery": "nimh-aa", "soc": 0.5,
"ambient": 25}`; it then may not set `vbat` or `temp` but may change
`ambient`, and without it `asil run` behaves as before.

Limits of the model:

- No brown-out. When the cell cannot carry the load, the boost hiccups at
  its undervoltage threshold and the MCU keeps running at any voltage; a
  real light may reset instead.
- The D3AA's boot-time weak-battery check (`detect_weak_battery` in the
  fork's `hwdef.c`) loads the cell and measures within a few milliseconds,
  inside one plant tick, so it reads the unloaded voltage and never sees
  the sag. Weak cells are caught later by the running low-voltage check.
- Parameters marked as estimates in the model files are not measured; the
  e2e tests check directions and orders (falls, rises, below), not values.

## Known firmware behaviour

Some e2e tests pin down current Anduril behaviour that looks like a bug, so
that a change in it is noticed. They are not requirements:

- `e2e/d3aa_test.go` `TestD3AAEarlyClickStepsDown`: a click within about
  4 s of power-up reaches level 50 and then steps down, because the
  temperature low-pass starts from 0 and reads about 213 C until it settles.
  This is finding 1 of the host-build spike (`spike/host-build/FINDINGS.md`,
  section 4.3, "Finding (Anduril behaviour, not the harness)"; recommendation 7
  is to report it upstream). The spike directory was removed when change
  `p1-host-firmware-d3aa` was archived; read the file with
  `git show ef6a91a:spike/host-build/FINDINGS.md`, and see the archived spike
  change `openspec/changes/archive/2026-12-17-spike-host-build-d3aa/`.

## License

Copyright (C) 2026 Thomas A.

GPL-3.0-or-later, the same license as Anduril; see [LICENSE](LICENSE). The
patches in `suite/patches/` are changes to Anduril and carry its copyright.
