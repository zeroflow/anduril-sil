# anduril-sil

A software-in-the-loop (SiL) test bench for the Anduril flashlight
firmware. It runs the real, unmodified Anduril UI and FSM sources for a
target as an x86-64 Linux program against a simulated MCU, and drives it
from Go in deterministic virtual time. A scenario of button presses,
battery voltage and temperature runs in milliseconds and gives the same
trace every time.

Three parts:

- **Host firmware.** The Anduril fork (branch `sil-host`) adds `arch/host/`:
  libc stand-ins, a build-time device header rewrite, and a simulated
  avr32dd20 (time, clocks, PIT, ADC, pin interrupts, sleep, per-write
  register side effects). `bin/build-fw.sh` builds a target from the fork
  commit pinned in `anduril.lock`. The AVR build stays byte-identical.
- **Sim-bus.** One NDJSON frame per line over a Unix socket, in lockstep:
  the simulator grants sim time with `run`, the firmware runs exactly that
  far, reports its output changes with their sim times, and answers `done`.
  The contract is [`protocol/PROTOCOL.md`](protocol/PROTOCOL.md).
- **Go side.** `internal/bus` (codec and lockstep session), the `asil`
  command line (`cmd/asil`), and the e2e tests in `e2e/`.

Background: [`docs/initial-idea.md`](docs/initial-idea.md). The change that
built this is `openspec/changes/p1-host-firmware-d3aa`.

## Prerequisites

- Linux x86-64 with gcc 14 (TSan instrumentation and UBSan), Python 3 and
  Go 1.27.
- The Anduril fork checkout at `~/anduril-fork` (or set `ANDURIL_DIR`) with
  the commit from `anduril.lock`, and the gitignored DFP in
  `arch/dfp/avrdd/` (copy it from a checkout that ran `./make dfp`).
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
| `make e2e` | End-to-end scenarios against the real D3AA firmware. |
| `make check-avr` | Build `TARGET` with avr-gcc from trunk `71fe301` and from the lock commit, and compare the hex files byte for byte. |

The build reads the fork only through `git archive` of the pinned commit:
it never changes the checkout's working tree, index or branch. To test a
new fork commit, put its hash into `anduril.lock`.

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
build/asil up demo --manual          # build hank/emisar-d3aa, boot it, wait for the handshake
build/asil status demo
build/asil watch demo --kind in,out > build/demo.ndjson &   # follows until down
build/asil step 8s                   # manual time: advance 8 s of sim time
build/asil press 1C                  # one click: the main LED turns on
build/asil set vbat=3.2 temp=45
build/asil press 1H --hold 2000      # a held press of 2 s: ramp up
build/asil list
build/asil down demo
build/asil run e2e/testdata/d3aa-click.json --trace build/click.ndjson
```

| Command | What it does |
|---|---|
| `up NAME` | Resolve the firmware (build `--target`, default `hank/emisar-d3aa`, or use `--fw BINARY`), start the supervisor and return after the firmware's handshake. Flags: `--manual`, `--speed`, `--vbat` (3.7), `--temp` (25), `--fresh-eeprom`, `--wall-limit` (10s). |
| `down [NAME]` | Stop the instance; `stopped:false` when it was not running. |
| `status [NAME]` | Phase (`starting`, `ready`, `halted`, `stopping`), sim time, inputs, last outputs, boots, the last firmware end, and real-time lag. |
| `list` | The live instances. |
| `set CH=V...` | Set `button` (0/1), `vbat` (0–10 V) and `temp` (−40–150 C) at one sim time. |
| `press SEQ` | Press the button in click notation (below). |
| `step DURATION` | Manual mode only: advance sim time by a Go duration (`100ms`, `8s`). |
| `watch [NAME]` | A `snapshot` line, then one line per event (`in`, `out`, `boot`, `end`, `phase`), then a `stopped` line. `--kind in,out`, `--ch PATTERN` (shell pattern), `--count N`. |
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
