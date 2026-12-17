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
- **Go side.** `internal/bus` (codec and lockstep session) and the e2e tests
  in `e2e/`.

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
