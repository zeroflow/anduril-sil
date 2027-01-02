# anduril-sil

A software-in-the-loop (SiL) test bench for the Anduril flashlight
firmware. It runs the real, unmodified Anduril UI and FSM sources for a
target as an x86-64 Linux program against a simulated MCU, and drives it
from Go in deterministic virtual time. A scenario of button presses,
battery voltage and temperature runs in milliseconds and gives the same
trace every time. Seven targets have a suite and a plant model: the Emisar
D3AA (`hank/emisar-d3aa`, avr32dd20), the FireFlies X4 Stellar
(`fireflies/lume-x1/attiny1616`, model 0461), the Emisar D4K with the
3-channel driver (`hank/emisar-d4k-3ch`, attiny1634, model 0151), the Emisar
D4S (`hank/emisar-d4s`, attiny85, model 0131), the Emisar D4v2 with the
FET+1 driver (`hank/emisar-d4v2`, attiny1634, model 0113; not its other drivers),
the same light with the boost driver "0273" (`hank/noctigon-dm11/boost`, attiny1634, model 0273; other
lights have this driver too and need another model), and the Emisar D1 with the linear driver
(`hank/emisar-d1v2/nofet`, attiny1634, model 0125; not its other drivers).
The D4K, the D4S, the D4v2, the 0273 and the D1 have no host build: their real AVR image runs in the emulator yasimavr, or in a
second one, simavr (`--backend simavr`). The D3AA
and the X4 Stellar have both: the host build, and their AVR image in the
emulator yasimavr (`--backend avr`). The plant closes the loop: the
LED current the firmware commands drains a simulated cell and heats the
light, and the firmware reads back the sagging voltage and the rising
temperature.

Three parts:

- **Host firmware.** The Anduril fork (branch `sil-host`) adds `arch/host/`:
  libc stand-ins, a build-time device header rewrite, and a simulated
  avr32dd20 or attiny1616 (time, clocks, PIT, ADC, pin interrupts, sleep, per-write
  register side effects). `bin/build-fw.sh` builds a target from the fork
  commit pinned in `anduril.lock`. The AVR build stays byte-identical.
- **AVR backend.** `backend/yasimavr/` runs the unmodified AVR image in yasimavr,
  with the same command line and bus as a host build ("AVR firmware in yasimavr"
  below): next to the host build for attiny1616 and avr32dd20 targets, as the
  default for attiny1634 and attiny85 targets. For these two, `backend/simavr/`
  is a second emulator to check the first ("AVR firmware in simavr").
- **Sim-bus.** One NDJSON frame per line over a Unix socket, in lockstep:
  the simulator grants sim time with `run`, the firmware runs exactly that
  far, reports its output changes with their sim times, and answers `done`.
  The contract is [`protocol/PROTOCOL.md`](protocol/PROTOCOL.md).
- **Go side.** `internal/bus` (codec and lockstep session), the plant
  (`internal/plant`, its physics in C++ and called through cgo, models in [`plant/`](plant/README.md)), the `asil`
  command line (`cmd/asil`), and the e2e tests in `e2e/`.

Background: [`docs/initial-idea.md`](docs/initial-idea.md). The changes that
built this are under `openspec/changes/` (P1 host firmware and `asil`, P2
plant, P3 suite and CI, P4 attiny1616 and the X4 Stellar, P5 simavr and
the D4K, P6 yasimavr for the X4 Stellar, P7 yasimavr for the D3AA, P8
yasimavr for the D4K, P8b both emulators for the attiny85 and the D4S,
P10 the D4v2, P11 the boost driver 0273, P12 the D1).

## Prerequisites

- Linux x86-64 with gcc 14 (TSan instrumentation and UBSan) and g++ (Debian/Ubuntu: `build-essential`),
  Python 3 and Go 1.27. `asil` itself needs g++ to build, because the plant is C++. Without it, or with
  `CGO_ENABLED=0`, the build stops with an error that says so.
- The Anduril fork checkout at `~/anduril-fork` (or set `ANDURIL_DIR`) with
  the commit from `anduril.lock`, and the gitignored DFPs in
  `arch/dfp/avrdd/` (D3AA) and `arch/dfp/attiny1616/` (X4 Stellar); copy
  them from a checkout that ran `./make dfp`.
- For the D4K, the D4S, the D4v2, the 0273 and the D1 (and `make e2e`, which runs it): avr-gcc and avr-libc in
  `PATH` (Debian/Ubuntu: `gcc-avr avr-libc`), or Docker and an image that has
  them, named by `AVR_IMAGE` (default `anduril-build:latest`). The first
  build fetches simavr, unless `SIMAVR_DIR` names a checkout with the commit
  from `simavr.lock`.
- For the X4 Stellar's AVR image (`--backend avr`, and `make e2e`): avr-gcc
  as for the D4K, the attiny1616 DFP with its `gcc/` directory, and to build
  yasimavr g++, Python 3 with headers and venv, and the libelf headers
  (Debian/Ubuntu: `g++ python3-dev python3-venv libelf-dev`). The first build
  takes a minute or more and fetches yasimavr and six Python packages, pinned by
  version and hash, from PyPI. `YASIMAVR_DIR` names a checkout with the
  commit from `yasimavr.lock` instead of the fetch.
- For `make browser` and `make browser-check`: what the AVR images and yasimavr need, Docker for the pinned
  Emscripten image (about 3 GB), and for the check Node 22 and a Chrome.
- For `make check-avr`: Docker and the image `anduril-build:latest`
  (avr-gcc 14).

## Commands

| Command | What it does |
|---|---|
| `make asil` | Build the `asil` command line into `build/asil`. |
| `make fw` | Build the host firmware for `TARGET` (default `hank/emisar-d3aa`) into `build/<sha>/<target>/anduril-host`, with a `build-record.txt` naming the commit and target. Skipped when up to date. |
| `make fw-ubsan` | The same with UBSan (abort on the first report), into `build/<sha>/<target>-ubsan/`. |
| `make test-c` | The fork's C unit tests (runtime under ASan+UBSan) and the C codec test against `protocol/vectors/frames.tsv`, on the pinned commit. |
| `make test` | `go vet` and the Go unit tests: codec vectors, the lockstep session and the scenario driver against the fork's fake test firmware. |
| `make uitest` | The tests of the web page in a headless Chrome (`google-chrome` or `chromium` in the PATH, or `ASIL_CHROME`); fails without one. Needs no firmware. |
| `make browser` | Build the browser core, emulator and plant as WebAssembly, into `build/browser/site`, and the page that uses it into `build/browser/page`. |
| `make browser-check` | The same, and compare it with `asil` for every suite scenario of every light: the traces must be identical. Then the operations of the page, and the page in a headless Chrome. |
| `make e2e` | End-to-end scenarios against the real D3AA, 0461, D4K, D4S, D4v2, 0273 and D1 firmware. |
| `make e2e-golden`, `make e2e-rest` | The same in two groups: the tests whose names end in `Goldens` or `Compare`, and all others. CI runs both in parts, such as `make e2e-rest PART=1/3`. |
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

## AVR firmware in simavr

A host build compiles Anduril for x86-64, where `int` has 32 bits; on AVR it
has 16. An overflow in ramp, voltage or temperature code can therefore stay
invisible. For an attiny1634 or attiny85 target, `bin/build-fw.sh` therefore runs
Anduril's own `./make` with avr-gcc. The default runs that image in yasimavr (next
section); `--backend simavr` embeds it, unchanged, with simavr:

```sh
bin/build-fw.sh hank/emisar-d4k-3ch --backend simavr
cat build/*/hank/emisar-d4k-3ch@simavr/build-record.txt    # simavr commit, patches, avr-gcc version
build/asil up d4k --target hank/emisar-d4k-3ch --backend simavr --manual
build/asil step 8s -i d4k
build/asil press 1C -i d4k
build/asil down d4k
```

- `simavr.lock` pins the simavr commit. `backend/simavr/patches/` holds our
  fixes; a patch that no longer applies fails the build with its name.
- `backend/boards.def` has one line per target, for both emulators. A new
  attiny1634 or attiny85 light needs a line there and, for the plant, a light model.
- Code takes sim time here, so every firmware change moves all later times by
  microseconds. Two settings in the suite manifest deal with that:
  `golden_tolerance_ms` and `settle_us` (see "Suite").
- **What to trust:** arithmetic, UI logic and register values. Both emulators
  of these chips agree within 5 ms ("Comparing the two emulators of the
  D4K"), but nothing here was measured on a real chip.
- **simavr gaps**, known and left as they are. The D4K, the D4S, the D4v2, the 0273 and the D1 do not depend
  on them; the tests in `e2e/avrclassic_test.go` list them and fail when one is gone:
  a pin with a pull-up
  that nothing drives reads low; after a wake-up the instruction behind SLEEP runs
  before the interrupt (`e2e/attiny85_test.go` shows this one on the attiny85, too).
- Both chips take 25 ADC clocks for the conversion after a change of the ADC
  reference.
- **The D4S and the D4v2** measure the battery without a divider: the 1.1 V bandgap
  against VCC. `boards.def` says so with `vcc-DROP`, the drop of the diode in
  front of the chip: 0.20 V (D4S) and 0.17 V (D4v2), the firmware's own constants, not
  measured on a light.
  The programs in `backend/attiny85/test/` check what the D4S uses, each
  with its datasheet chapter, in both emulators.
- **The D4v2** dims with timer 1 and changes its period (ICR1) with the level.
  Two patches add that and the bandgap measurement to simavr's attiny1634; `vcc.c`
  and `dyntop.c` in `backend/attiny1634/test/` check both emulators.
- **The 0273** is wired like the D4K and dithers one PWM of timer 1 in its overflow
  interrupt, 7,840 times a second. It writes to that timer's counter: `tcnt1.c`.
- **The D1** has the board of the KR4 without its FET. It dims one regulator with timer 1 and
  changes the period with the level, as the D4v2 does.

The spike that led here: [`docs/spikes/avr-emulator.md`](docs/spikes/avr-emulator.md).
Fixes prepared for simavr and Anduril PR #148:
[`docs/upstream/`](docs/upstream/README.md).

## AVR firmware in yasimavr

`--backend avr` runs the unmodified AVR image in
[yasimavr](https://github.com/clesav/yasimavr), for an attiny1616 or avr32dd20
target (X4 Stellar, D3AA) instead of the host build. For an attiny1634 or attiny85
target (D4K, D4S, D4v2, 0273, D1) that is the default:

```sh
bin/build-fw.sh fireflies/lume-x1/attiny1616 --backend avr
cat build/*/fireflies/lume-x1/attiny1616@avr/build-record.txt   # yasimavr commit, patches, avr-gcc version
build/asil up x4 --target fireflies/lume-x1/attiny1616 --backend avr --manual
build/asil step 8s -i x4
build/asil press 1C -i x4
build/asil down x4
backend/yasimavr/build.sh --test        # yasimavr's own tests, with our patches
```

- Both builds sit side by side; the AVR one is in `<target>@avr/`. The D4K, the
  D4S, the D4v2, the 0273 and the D1 have no host build: yasimavr's is in `<target>/`, simavr's in `<target>@simavr/`. Without
  `--backend`, `asil` uses the host build where the target has one. Every
  result and report names the backend.
- The executable is a small launcher: yasimavr describes its chips in Python,
  so it starts the Python of the emulator build (`build/yasimavr/`), which
  hands over to C++ code. It needs the files next to it.
- `yasimavr.lock` pins the yasimavr commit. `backend/yasimavr/patches/` holds
  our fixes, and `backend/yasimavr/test/` one AVR program per fix, run by
  `make e2e`.
- `--isr-cycles` on the firmware's command line reports the length of the ADC
  interrupt in CPU cycles.
- **What was checked for the attiny1616** with these programs or the X4's own
  image, against the datasheet and the instruction set manual: instruction and interrupt timing,
  RTC and PIT, timers on their own clock, EEPROM, ports, ADC rate and
  sample settings, ADC in standby and power-down. Nothing else: yasimavr may
  have more errors in parts that no light has used yet.
- **The avr32dd20** is not in yasimavr. Our patches 0009 to 0013 add it:
  clock, EEPROM controller, ADC, DAC, references, signature row and the chip
  description. The programs `dd-*.c` and the D3AA's own image check clock
  selection, ADC rate and formats, DAC, both references, EEPROM time and the
  halt of a load during a write, instruction and interrupt timing, and the
  description against the device pack. **Not modelled:** PLL, external clocks,
  flash writes, differential ADC mode, window comparator, and every
  peripheral that the D3AA does not use. An access to one of these ends the
  run as a `crash` that names the register and the program counter. Timers,
  ports and RTC are yasimavr's own: modes that the D3AA does not use are not
  checked there.
- On the avr32dd20 a protected clock, reset or EEPROM register must be written
  within 4 instructions of its unlock (`CCP`), as on the chip. A later write
  ends the run too; the chip would ignore it.
- **The attiny1634** is not in yasimavr either, and its older AVR library had
  errors; one of them ends every run at the first interrupt. Patches 0014 to 0025 correct them
  and add the chip. The programs in `backend/attiny1634/test/` run in both
  emulators, each against a value from the datasheet or the instruction set
  manual: instruction and interrupt timing, ADC rate and first conversion, both
  timers in phase-correct mode, clock prescaler, watchdog in both modes,
  pull-ups, pin change wake-up, EEPROM time and contents. The description is
  checked against avr-libc's `iotn1634.h`. **Not modelled:** USART, TWI, USI,
  analog comparator, self-programming, external clocks, other clock sources,
  oscillator calibration, power reduction, prescaler hold. An access ends the
  run as a `crash`, and so does a write to CLKPR more than 4 instructions after its
  unlock.
- **Open on the attiny1634**, only a real chip can tell:
  - A CPU write of 0 to TCNT0 in phase-correct mode sets TOV0 at once in both
    emulators. The datasheet's wording (table 11-1, 11.7.4) says so without
    naming CPU writes. The firmware does this at every level change.
  - The same for TCNT1 and TOV1 (table 12-1, 12.8.4), which the 0273 writes when it
    turns on or off. 12.6.3 advises against a write of 0 while the counter counts down,
    without saying what follows. The firmware does it in about half of these writes. Both
    emulators set TOV1 and count up from 0; a chip might skip the turn at 0 once.
  - A free-running conversion takes 13 ADC clocks in the text of 19.5 and 14
    in table 19-1. Both emulators use 13.
  - WDTCSR: table 4-1 lists it as protected by CCP, table 8-3 and 8.5.2 describe
    changes without it. Neither emulator checks it.
  - The bandgap needs up to 1 ms to settle after it is selected (table 19-4). Neither
    emulator models that; the D4v2 drops one result of 0.4 ms and uses the next.
  - A new TOP of timer 1 that is already below the counter: no test program checks what
    follows. The firmware avoids it.
  - A wake-up takes 6 clocks of start-up (table 6-2) and 4 more until the
    interrupt (4.7.1). Neither emulator models them.
- yasimavr reads TCNT0 up to one clock wrong right at its top and bottom, so
  `cycles.c` measures in the middle of the range.
- The start of the oscillators after sleep (24 us, and 115 us from power-down)
  is not modelled, nor is the auto-tune of the 12 MHz oscillator.
- The D3AA runs the ADC at 3 MHz, above the datasheet's maximum of 2 MHz. The
  emulator accepts that and stays exact
  ([draft](docs/upstream/README.md)).
- ADC codes for `vbat` and `temp` are set to the host model's codes, not
  derived independently.
- Speed: the plant scenario with 107 s of sim time takes about 13 s. The whole
  X4 suite takes about 35 s on 16 cores, the D3AA's 13 s, and the D4K's and
  the D4v2's about 120 s each, against 75 s in simavr; the 0273's about 145 s and 85 s. Most of that is `plant-thermal` and the
  thermal replay, where the light is awake for minutes.

The two backends differ on purpose in what they can show. The host build is
fast and exact in its registers, but charges code no time, except the ADC
interrupt in delays and EEPROM writes (fork `arch/host/README.md`, "ADC
interrupt time" and "EEPROM write time"). The interrupt takes 13 % of the CPU
while the light is awake: without it the host build blinked a battery readout
15 % too fast. The first save of the whole configuration holds the light for
0.26 s (D3AA: 0.66 s). The AVR image has 16-bit integers
and real code time.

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
| `up NAME` | Resolve the firmware (build `--target`, default `hank/emisar-d3aa`, for `--backend host\|avr\|simavr\|yasimavr`, or use `--fw BINARY`), start the supervisor and return after the firmware's handshake. Flags: `--manual`, `--speed`, `--fresh-eeprom`, `--wall-limit` (10s); `--plant auto\|on\|none` (below); with the plant `--battery` (the light's default cell), `--led` (the light's own LED), `--soc` (0–1, default 1) and `--ambient` (−40–60 C, default 25); without it `--vbat` (3.7) and `--temp` (25). `--web` serves a page ("Web UI" below), with `--listen`, `--web-port`, `--allow-host` and `--ui-dir`. |
| `down [NAME]` | Stop the instance; `stopped:false` when it was not running. |
| `status [NAME]` | Phase (`starting`, `ready`, `off` with an open tailcap, `halted`, `stopping`), sim time, inputs, last outputs, boots, the last firmware end, real-time lag, and `plant` (light, LED, `tier`, battery, ambient and the last `plant.*` values; `null` without a plant). `paused`, `tailcap` and `web` are there only when they apply. |
| `list` | The live instances. |
| `set CH=V...` | Set `button` (0/1), and without a plant `vbat` (0–10 V) and `temp` (−40–150 C), with one `ambient` (−40–60 C), at one sim time. The other mode's channels fail with `wrong_mode`. |
| `press SEQ` | Press the button in click notation (below). |
| `step DURATION` | Manual mode, or while paused: advance sim time by a Go duration (`100ms`, `8s`). |
| `tailcap open\|closed` | Cut the power or give it back: the firmware ends on the spot (`power_cut`) and boots anew with its EEPROM. Sim time and the heat of the light go on. Also brings a halted instance back. |
| `light [TARGET]` | Go on with another light in the same instance (see Web UI), or with `--led ID` and no target in the same light with another LED. The answer names both, with their `tier`. |
| `cell [ID]` | Swap the cell for a type that fits (default: the same again) with `--soc` (default 1): power cut, new cell, boot, all at one sim time. With an open tailcap the light stays off. Needs the plant. |
| `pause`, `resume`, `speed N` | Real-time mode: stop time, let it go on, change `--speed` while the instance runs. A `press` while paused fails with `paused`. |
| `live`, `history` | What the page sees (`up --web` only): the whole light as one object with decoded aux LEDs and the last clicks; and the recent past, `--window 60s` (up to 1h), `--points 2000`. |
| `catalog`, `recording ID` | The lights, the LEDs and cells that fit and the recordings of the running light; one recording with its time counted from the start of the run. |
| `watch [NAME]` | A `snapshot` line, then one line per event (`in`, `out`, `boot`, `end`, `phase`), then a `stopped` line. `--kind in,out`, `--ch PATTERN` (shell pattern), `--count N`. |
| `check` | Run a target's suite (below): `--target` (default `hank/emisar-d3aa`), `--backend host\|avr\|simavr\|yasimavr`, `--out DIR` (required), `--update-golden`, `--only NAME` (one scenario with its replays, or one replay). Exits 0 when every check passes or is a known issue, else 1 with `checks_failed`; a target without a suite fails with `no_suite`. |
| `compare` | Run a target's scenarios on two backends and compare the traces ("Comparing the two backends"): `--target` and `--out DIR` (both required), `--only NAME`, `--backends A,B` (default: the host build and the AVR image, else the two emulators). Exits 1 with `backends_differ` when a scenario is beyond the tolerance, and with `backend_unavailable` for a backend the target does not have. |
| `run SCENARIO --trace FILE` | Run a scenario file without an instance and write the NDJSON trace (the replacement of the former `cmd/asil-drive`). Flags: `--target`, `--backend`, `--fw`, `--grant-us`, `--eeprom`, `--test-no-adc`; the firmware's stderr goes to `FILE.stderr`. An end other than `bye` exits 1 with `firmware_ended`. |

**Which instance.** An instance command takes the name as a positional
argument where it has one, or as `-i/--instance`; otherwise
`$ASIL_INSTANCE`; otherwise the only live instance. With none or several
it fails with `instance_ambiguous` and lists the candidates.

**Which backend.** `up`, `run` and `check` build the host build where the
target has one, else the AVR image; `--backend` chooses. `avr` is the target's
emulator yasimavr. `simavr` names the second one of the D4K, the D4S, the D4v2, the 0273 and the D1. One that the target does not have fails with `backend_unavailable`
before anything is built. An instance's EEPROM belongs to the target, so it
can go from one backend to the other.

**Time modes.** By default an instance runs in real time, paced in 10 ms
ticks at `--speed` (0.01 to 1000) times wall-clock speed; outputs keep their
exact sim times. A backend that is slower than `--speed` runs as fast as it can:
once it is more than 2 s behind, the schedule moves, not the sim time, so heat and
firmware timers miss nothing. `status` counts that as `skipped_us`; `lag_us` is the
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
fails with `target_mismatch` unless `--fresh-eeprom`). With `--web` each further
target has an `eeprom-TARGET.bin` of its own instead.
`$XDG_RUNTIME_DIR/asil/NAME/` (default `/tmp/asil-$UID/NAME/`) holds the
running instance: `api.sock` (the supervisor's HTTP API, mode 0600),
`run.json`, `spec.json`, `build.log`, `serve.log` and `firmware.log`. It is
removed on `down`.

**Finding the repo.** `up` and `run` build firmware with this repo's
`bin/build-fw.sh`. The repo is `$ASIL_REPO` if set, else the first directory
with `anduril.lock` and `go.mod` above the working directory, else above
the `asil` executable.

### Web UI

```sh
build/asil up d1 --target hank/emisar-d1v2/nofet --web   # prints web.url, http://127.0.0.1:8054/
```

`--web` serves a page for the running light: its output, LEDs and temperatures, a
scope, and the button. Off by default; without it the instance opens no port and
records nothing for the page. Everything the page shows and does, the CLI can too;
[`docs/web-api.md`](docs/web-api.md) is the contract between the two.

| Flag | Effect |
|---|---|
| `--listen IP` | default `127.0.0.1`, this machine only; `0.0.0.0` is every interface |
| `--web-port N` | default: the instance's own port, chosen once from 8054 on and kept in `identity.json`. A taken port fails with `port_in_use`; it never moves |
| `--allow-host NAME` | also accept requests to this host name (repeatable) |
| `--ui-dir DIR` | serve the page from a directory instead of the binary |

**The page has no login**, and no encryption. Whoever reaches the address can watch and drive the
instance, so use `--listen` only in a network you trust. Requests are accepted for IP addresses, `localhost`, this machine's name
and `--allow-host` only; other sites can neither change anything nor open the
stream; `down` stays on the CLI.

The button goes down and up when the page's messages arrive. If the connection is
lost, the bench lets go of a button the page held, within about 3 s.

**Another light.** Choosing one in the page, or `asil light TARGET`, goes on with it in the
same instance and at the same address; each light keeps its own EEPROM there
(`--fresh-eeprom` erases only that of the light it starts), and speed, room temperature and a pause stay. The present
light runs until the other firmware is built, and comes back as it was set, but cold, if that one does not start.
`asil light --led nichia-519a-5000k-r9080` changes only the LED and answers with its full name: the light starts anew and cold, with its settings, cell
and charge. `asil catalog` names the LEDs that fit (`leds`).

**The LED** is chosen beside the cell (on a phone below CELL, LED). INFO says what its values come from, and where it is now. The
value under the lumens turns red when one LED gets more than it is rated for, or more than anybody tested. Nobody
measured the lights with another LED than their own, so there are no recordings to compare with then.

**How far to trust it** stands behind each light and LED in the lists, in INFO, and as `tier` in `asil status`, `asil light` and
`asil catalog`. It belongs to the light together with its LED:

| `tier` | What was measured | With its own LED |
|---|---|---|
| `measured` | This light with this LED. Brightness in percent and head temperature are fitted to it; lumens are still an estimate. | D4v2 (FET+1), D4v2 (boost), D1 (linear), X4 Stellar |
| `derived` | The type of driver, but not this combination: either the light was measured with another LED, or only another light was. | D4K, D4S |
| `estimated` | Nothing. Everything comes from sources and estimates. | D3AA |

**Lumens are estimates**, for every light: the recordings know the light in percent only. The
page marks them `EST` and says what they rest on (`lumens_basis` in `plant/lights/`).

**Compared with a recording** the firmware may step down at another moment: the temperature
sensors of the measured lights read several degrees low, and the bench has an exact one.
`asil up --sensor-offset=-8.1` or `asil set sensor_offset=-8.1` takes over such an error;
`asil catalog` names it for the measured light (`light.measured`).

**Which UI.** With a blank EEPROM every light here starts in Anduril's simple UI, which has no
turbo; 10H from off leaves it, 10C turns it on. The page and `asil live` show which one is on.

Limits: a flash of light shorter than 10 ms can be missed. A cell swap does not
change a temperature, as the model has none for the cell alone. A power cut is
sharp: no capacitor keeps the MCU alive, and an EEPROM write is never cut in half.
The host build does not report the voltage and temperature the firmware measured.
The recordings on offer are listed in `docs/hardware-checks/recordings.toml`.

## Browser core

`browser/` is the bench without a server: yasimavr, the run loop of the AVR backend and the plant in one
WebAssembly module per chip. The page below runs on it.
`asil` stays the reference.

- **The same code.** `core.cpp` includes `backend/yasimavr/bus.cpp` and uses `internal/plant`; it replaces only
  Python, the socket and the files. `gen_chip.py` writes the chip as C++ from yasimavr's own description, with
  the same patches, and stops at anything it does not know.
- **Lights are data.** `cmd/browserdata` writes `data.json` with the numbers of all lights and cells. Image and
  symbols are given at run time; without symbols (an own `.hex`) everything works but level, state name and the
  firmware's readings (`dbg.*`). On the D4K and the 0273 the plant needs the level as well (`pwm.*`); without
  symbols the core counts it from the PWM registers (`[dither]` in the light's model), exact once a level stands.
- **Use.** `bench.mjs` boots one light and runs it, in Node or in a page; `scenario.mjs` plays a scenario file.
- **The comparison** (`compare.mjs`) plays each scenario in the core and in `asil run` and compares the traces
  as text. There is no tolerance. Then each light plays a short turbo with another LED than its own; with `--leds` it
  plays one with every LED that fits. A difference names light, scenario and line; both traces are in
  `build/browser/traces`.

```bash
make browser-check
node browser/compare.mjs hank/emisar-d4v2       # one light, after make asil browser
node browser/compare.mjs --leds hank/emisar-d4v2   # with every LED that fits
```

## The page without a bench

`build/browser/page` is the page of `asil up --web` with the light in the browser: static files, for any web server.

```bash
make browser
python3 -m http.server -d build/browser/page 8000
```

- **Firmware.** It starts the newest official release, from the catalogue of the
  [web flasher](https://zeroflow.github.io/anduril-webflasher/), and checks its SHA-256. The key "Image" in the header
  (on a phone below SIM) opens the dialog for an own `.hex`. The light is taken from the model number in it. A file that
  is damaged, is for another chip or does not start is refused, and the light that runs goes on. The file does not
  leave the browser. Without a network the page says so and takes an own file.
- **Unknown.** An image does not say where level and state are, so the page shows neither.
- **Settings** are kept for each light and image while the page is open, not longer.
- **Parts.** `session.mjs` does what the supervisor does: pace, presses, tailcap, cell, clicks, samples.
  `operations.mjs` plays one script in it and in `asil` and compares everything. `worker.mjs` runs it beside the page,
  `image.mjs` reads files and catalogue, and `page/client.js` takes the place of `ui/web/js/client.js`.
- **Address.** `?light=0151` opens a light by its model number, `&led=osram-cslnm1` with that LED. `?catalogue=PATH` takes another catalogue, on the same
  server.
- **Tested** in Chrome, also with the sizes and touch events of phones. The page was tried on a real Android phone: buttons, hold and layout work. Not tested: Safari and Firefox.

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
build/asil check --target fireflies/lume-x1/attiny1616 --backend avr --out build/sil-x4-avr   # the same on its AVR image
build/asil check --target hank/emisar-d4k-3ch --out build/sil-d4k           # the D4K suite, on AVR code
build/asil check --target hank/emisar-d4k-3ch --backend simavr --out build/sil-d4k-simavr   # the same in the second emulator
build/asil check --target hank/emisar-d4s --out build/sil-d4s               # the D4S suite, on AVR code
build/asil check --target hank/emisar-d4v2 --out build/sil-d4v2             # the D4v2 suite, on AVR code
build/asil check --target hank/noctigon-dm11/boost --out build/sil-dm11b    # the 0273 suite, on AVR code
build/asil check --target hank/emisar-d1v2/nofet --out build/sil-d1v2       # the D1 suite, on AVR code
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
   no commanded LED current; `level_settle_us` in the manifest gives it a settle
   time of its own), `sleep_off` (boost off and no current in
   standby and power-down), `power_off` (the enable pins drop only while
   the output clamp holds), `never_stuck` (back in `off_state` within 30 s
   after the scenario), `aux_chatter` on scenarios marked `chatter`
   (at most one aux colour change per 60 s window from 60 s on),
   `sleep_voltage` on scenarios marked `sleep_voltage` (the aux colour
   changes within 10 s of every scripted `vbat` step), and
   `thermal_regulation` on plant scenarios with
   `thermal = { max_c = C, by_ms = MS }` (hotter than `max_c` before `by_ms`,
   never after it). With `settle_us` in the manifest, `level_zero` and the
   aux colour checks ignore states that last at most that long.
4. Compare the goldens of the scenarios marked `golden`: byte for byte, or,
   with `golden_tolerance_ms` in the manifest, per channel the same values in
   the same order, each within that time. Values held for less than 100 us
   are then left out.
5. Apply the known issues and run the bug replays.

The output directory holds `verdict.json` (every check), `junit.xml` (one
test case per check), `summary.md` (counts, failures with the differing
golden channels, known issues, replays) and `traces/` (the NDJSON trace of
every scenario, escape included). Two runs on the same lock give identical
files.

On a target with two backends, runs on the AVR image take the time
tolerance and `settle_us` from the manifest's `[avr]` table and have goldens
of their own in `golden-avr/`. `--update-golden` touches only the goldens of
the backend it runs on. The D4K, the D4S, the D4v2, the 0273 and the D1 have goldens for yasimavr only: their `[simavr]`
tables say `goldens = false`, and `asil compare` checks the two emulators
against each other instead. `verdict.json`, `junit.xml` and `summary.md` name the
backend.

**Goldens of the AVR image** match when a build runs a little later
(5 ms tolerance). A button change close to a tick of the firmware (every
15.625 ms) is the exception: on the X4 the scenarios `battcheck-3c`,
`aux-config-7c` and `turbo-2c` have a press about 0.1 ms after a tick. A
change that delays the start by more than that moves what follows by a whole
tick (15 ms) and needs new goldens. In `lockout-4c` and `ramp-stepped` every
button change lies about 8 ms from a tick, so a start 0.3 ms later still
matches. Place the clicks of new scenarios like that.

Layout:

```
suite/
  hank/emisar-d3aa/
    suite.toml          # scenarios with their flags, escape table
    scenarios/*.json    # scenario files (format above)
    golden/*.ndjson     # projected traces of the golden scenarios
    golden-avr/*.ndjson # goldens of the AVR image
  fireflies/lume-x1/attiny1616/   # the same for the X4 Stellar
  hank/emisar-d4k-3ch/            # the same for the D4K
  hank/emisar-d4s/                # the same for the D4S
  hank/emisar-d4v2/               # the same for the D4v2
  hank/noctigon-dm11/boost/       # the same for the 0273
  hank/emisar-d1v2/nofet/         # the same for the D1
  known-issues.toml     # expected violations on the lock commit
  replays/*.toml        # bug replays
  patches/*.patch       # the patches the replays apply
```

How to add:

- **A scenario:** put `scenarios/NAME.json` in the target's directory and a
  `[[scenario]]` entry with `name = "NAME"` into `suite.toml`. If the run
  ends in a state that 5 s and `1C` do not leave, add it to `[escape]`.
- **A golden:** set `golden = true` on the entry and run `asil check
  --update-golden`; review the new file under `golden/` and commit it (for
  the D3AA and the X4 Stellar also with `--backend avr`, for `golden-avr/`). A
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
`post-off-flash-4154e46` (upstream's post-off flash fix, reversed). Both
replay on both backends. The X4
Stellar suite has `x1-aux-chatter-canary` (the same bug and known issue on
0461) and `x1-sleep-voltage` (a voltage measurement that cannot finish while
the light sleeps; it re-creates in current sources the condition that
upstream describes in `847485c`). Both replay on both backends. The D4K suite has `d4k-aux-chatter-canary` (the same bug and
known issue on AVR code) and `d4k-therm-stepdown-floor` (thermal regulation
stops at level 130; the KR4 bug that upstream fixed in `43c020c`, re-created
on the D4K). The D4S suite has the same bug as `d4s-therm-stepdown-floor`. It has
no aux colour checks: its one aux LED has one colour. The D4v2 suite has both as
`d4v2-aux-chatter-canary` and `d4v2-therm-stepdown-floor`, the 0273 suite as `dm11b-…`, the D1 suite as `d1v2-…`.

### Comparing the two backends

`asil check` asks whether the firmware is right. `asil compare` asks whether
the bench is: how far the fast host build is from the real AVR image.

```sh
build/asil compare --target fireflies/lume-x1/attiny1616 --out build/cmp
build/asil compare --target hank/emisar-d4k-3ch --out build/cmp-d4k    # yasimavr against simavr
```

It runs every scenario of the target's suite on both, without the escape
sequence. Every channel of the golden projection must have the same values in
the same order, with a plant only `dbg.state` and `dbg.level`. States shorter
than `short_us` (X4: 250 us, D3AA: 600 us, D4K, D4S, D4v2, 0273 and D1: 400 us, default 200) are left out. The times may differ
by `tolerance_ms` plus `awake_percent` of the time the CPU was awake since the
last button change (20 ms and 5 %; D4K, D4S, D4v2, 0273 and D1: 5 ms and 1 %). For `carry_ms` (1000 ms) after a button
change, the tolerance from right before it still holds if it is larger: what
runs on over a press keeps the drift it had. The numbers are in the manifest's
`[compare]` table. A change that lies within its tolerance of the scenario's
end may be missing on one side.

`--out` gets `compare.json`, `summary.md` (per scenario the largest time
difference and the largest share of the tolerance used) and the traces of
both sides. A difference beyond the limits fails with `backends_differ`. A
`[[compare.difference]]` with `scenario`, `channel`, `from_ms` and `reason`
lists one as known; it covers nothing before `from_ms`. If it stops to occur,
the entry is stale and fails the comparison.

A `[[compare.thermal]]` with `scenario`, `from_ms`, `first_step_ms`,
`max_levels` and `reason` sets other limits for `dbg.level` in one plant
scenario, from its first thermal step-down after `from_ms` to the next button
change. The values and their order must be the same as everywhere. The first
step-down may be `first_step_ms` apart (X4: 2.5 s, about two of the firmware's
temperature checks), and the two levels at most `max_levels` (X4: 3) at any
time; the later steps have no time limit of their own. This passes a small
offset between the two temperatures, as long as every step still occurs. On the
host build of `plant-thermal`, most sensor errors up to +0.5 C on one side
pass; +0.75 C and more, and -0.1 C and less, fail.

Result for the X4 Stellar on the lock commit:

| Scenario | Largest difference | Most of the tolerance used |
|---|---:|---:|
| `boot` | +1.8 ms | 8 % |
| `on-off` | +32.8 ms | 49 % |
| `ramp-hold` | +16.9 ms | 25 % |
| `ramp-stepped` | +40.1 ms | 60 % |
| `turbo-2c` | +32.6 ms | 49 % |
| `battcheck-3c` (known difference) | +176.4 ms | 44 % |
| `lockout-4c` | +24.5 ms | 37 % |
| `aux-config-7c` | +10.6 ms | 8 % |
| `sleep-voltage` | +17.1 ms | 26 % |
| `aux-chatter` | -15.1 ms | 9 % |
| `plant-lvp` | -14.9 ms | 22 % |
| `plant-thermal` (thermal limits) | -1015.0 ms at the first step-down, later up to +3.6 s, 3 levels | 41 % |

`battcheck-3c` is the one known difference, on four channels from 16.3 s on.
The press at 16 s ends the battery readout, which the host build is 176.4 ms
ahead with. The mode ends only when the click has timed out, and by then the
host build has begun one more blink.

Result for the D3AA, without a listed difference:

| Scenario | Largest difference | Most of the tolerance used |
|---|---:|---:|
| `boot` | +3.0 ms | 6 % |
| `on-off` | +16.2 ms | 24 % |
| `ramp-hold` | +32.5 ms | 49 % |
| `ramp-stepped` | +24.0 ms | 35 % |
| `turbo-2c` | +32.9 ms | 47 % |
| `battcheck-3c` | +135.4 ms | 34 % |
| `lockout-4c` | -9.3 ms | 20 % |
| `aux-config-7c` | +3.0 ms | 6 % |
| `sleep-voltage` | +17.0 ms | 26 % |
| `aux-chatter` | -15.5 ms | 9 % |
| `plant-lvp` | +16.6 ms | 7 % |
| `plant-thermal` | +19.8 ms | 3 % |

`short_us` is 600 for the D3AA. States pushed on the way to another last up to
484 us there. The first level of the boot load test begins at any moment of the
ADC's rhythm and lasts 538 us on the host build and 482 us on the AVR image, so
the limit has to leave it out on both sides. The next levels last two ADC
results, 683 us, and count.

### Comparing the two emulators of the D4K

The D4K has no host build, so `asil compare` runs its image in yasimavr and in
simavr. Both execute the same instructions, and a difference is an error of
one of them. It is settled by the datasheet, the instruction set manual or a
cycle count, never by majority; a `[[compare.difference]]` between two
emulators needs a `source`. There is none on the lock commit:

| Scenario | Largest difference | Most of the tolerance used |
|---|---:|---:|
| `boot` | below 0.1 ms | 0 % |
| `on-off` | below 0.1 ms | 0 % |
| `ramp-hold` | -0.4 ms | 3 % |
| `ramp-stepped` | +0.8 ms | 2 % |
| `turbo-2c` | below 0.1 ms | 0 % |
| `battcheck-3c` | +0.2 ms | 0 % |
| `lockout-4c` | below 0.1 ms | 0 % |
| `aux-config-7c` | below 0.1 ms | 0 % |
| `sleep-voltage` | below 0.1 ms | 0 % |
| `aux-chatter` | below 0.1 ms | 0 % |
| `plant-lvp` | below 0.1 ms | 0 % |
| `plant-thermal` | below 0.1 ms | 0 % |

**The median.** These limits passed four errors of up to 4.5 ms: a shift of a few
microseconds can put a level change behind a PWM overflow instead of before it, so
the largest shift is much the same with and without an error. Between two emulators
the comparison therefore also fails when half of a scenario's changes are more than
100 us apart. The median is at most 1 us. With one of the four put
back, before patch 0031, it exceeded 100 us in 5 to 11 of the 12 scenarios. A small error in few changes
stays below it: a pin change interrupt that simavr forgot moved it by nothing.

`short_us` is 400: after a level change the firmware waits for the next overflow
of timer 0, up to 255 us, plus interrupts, and such states last 60 to about
400 us in both emulators.

What the comparison found before it had the median, tried once per row by taking
one correction out of one emulator:

| Taken out | `asil compare` | First difference |
|---|---|---|
| simavr: watchdog period | fails, 11 of 12 scenarios | 0.418 s, 111 ms |
| simavr: ADC conversion time | fails, 12 of 12 | 0.050 s, 20 ms |
| simavr: EEPROM busy time | fails, `aux-config-7c` | 9.451 s, 264 ms |
| yasimavr: interrupt entry (0 cycles instead of 4) | fails, 11 of 12 | 8.367 s, 14 ms |
| **simavr: TOV0 at a write of 0 to TCNT0** | **passes** | not seen: 28 % of the tolerance used instead of 13 % |

The last one stays hidden because a level change comes only about 0.25 ms later
without it (510 clocks at 2 MHz), and because the short states it lengthens are
left out. The test
program `tcnt0.c` covers it instead: `TestAVRTCNT0Write` fails for simavr without
the patch (TOV0 after 524 clocks, not 16). `TestD4KCompare` repeats the
comparison in CI, with the 16-bit canary and a longer ADC interrupt on one side,
which both must fail.

### Comparing the two emulators of the D4S

The same command and limits as for the D4K. All differences
are below 0.1 ms. The comparison found two errors
that all test programs had passed until then, both on simavr's side: the ADC fell
behind its prescaler, and our own clock switch took up to 3 cycles off the
watchdog each time. Each now has a program (`adcrate.c`, `clkmany.c`). Before,
the largest difference was 1.5 ms.

| Taken out of simavr | `asil compare` | First difference |
|---|---|---|
| watchdog period with WDCE | fails, 10 of 10 scenarios | 0.417 s, 112 ms |
| all ADC times | fails, 10 of 10 | 0.019 s, 6 ms |
| EEPROM busy time | fails, `aux-config-7c` | 9.969 s, 64 ms |
| 25 clocks after a reference change | **passes** | not seen: 7 % of the tolerance used; `adc.c` finds it |
| both drifts | **passes** | not seen: 4 %; `adcrate.c` and `clkmany.c` find them |
| WDE set by the unlock write | **passes** | not seen, no scenario reboots; `wde.c` and `reset.c` find it |
| phase-correct PWM | **passes** | not seen, no interrupt uses it; `pwm.c` finds it |

### Comparing the two emulators of the D4v2

The same command and limits. All differences are below 0.1 ms, the median is at most
1 us. Taken out of simavr:

| Taken out of simavr | `asil compare` | First difference |
|---|---|---|
| timer 1 with TOP in ICR1 | fails, 11 of 12 scenarios | 8.086 s, 11 ms |
| bandgap measurement | fails, 12 of 12 | 0.021 s, a state |

The 0273 and the D1 have the same limits, too. All differences are at most 0.1 ms (0273) and 0.2 ms
(D1), the median is at most 1 us.

For every light, the first step of a hardware check is the light's own temperature readout after at least
an hour at rest. Calibrate its sensor only after all runs.

[`docs/hardware-checks/x4-stellar.md`](docs/hardware-checks/x4-stellar.md)
lists bench predictions to compare with a real X4 Stellar, and
[`docs/hardware-checks/d4v2.md`](docs/hardware-checks/d4v2.md) those for a real D4v2,
with how to identify and back up the light first, the measurements of one light, and what they verify.
[`docs/hardware-checks/dm11b.md`](docs/hardware-checks/dm11b.md) has the same for a D4v2 with
the boost driver 0273: the prediction before the measurements, why it missed, the fit, and a
prediction for one more run.
[`docs/hardware-checks/d1v2.md`](docs/hardware-checks/d1v2.md) has the measurements to make on a D1
with the linear driver, when to switch it off, the predictions written before each run, why they missed, and the fit.

## CI

`.github/workflows/sil.yml` runs on every push and pull request. All jobs
check out the fork commit from the lock's `url` into `anduril/`, restore or
install the Atmel DFP, check out the emulator commits from `simavr.lock` and
`yasimavr.lock`, install avr-gcc and what yasimavr needs, take over the
built yasimavr, and set `ANDURIL_DIR`, `SIMAVR_DIR` and `YASIMAVR_DIR`
(`.github/actions/setup`).

- `yasimavr`: builds the emulator once per run, or takes it from the cache, and
  hands it to the other jobs as an artifact. `e2e-rest`, `e2e-golden`, `compare`, `browser` and the
  AVR entries of `sil` wait for it. They use it only if
  `backend/yasimavr/build.sh --key` gives the same name on their runner (lock, patches,
  package list, build script, Python, compiler), else they build their own and show a
  warning. If the build fails, all of them fail, too.
- `unit`: `make test`, `make test-c`. Does not wait.
- `uitest`: `make uitest` with the Chrome of the runner image. Does not wait, and needs neither firmware nor emulator.
- `e2e-golden` and `e2e-rest`: the e2e tests in two groups. The name of a test decides its
  group (`E2E_GOLDEN` in the Makefile). The golden group runs in two parts, the other in three, `make e2e-golden PART=1/2` and
  so on. The parts take turns through the tests, ordered by the last word of their names
  (`…Readings`, `…Measured`), because such tests take about as long for each light. So a new
  test or light needs no change here. For more parts, change only the `part` list of the matrix.
- `test`: fails unless `uitest` and the e2e jobs all succeeded and every e2e test ran in exactly one of
  them (`cmd/e2epart check` on the lists that they leave as artifacts).
- `sil`: `asil check` for every entry of the matrix
  (`hank/emisar-d3aa` and `fireflies/lume-x1/attiny1616` on both backends,
  `hank/emisar-d4k-3ch`, `hank/emisar-d4s`, `hank/emisar-d4v2`,
  `hank/noctigon-dm11/boost` and `hank/emisar-d1v2/nofet` in yasimavr). The reports are
  uploaded as the artifact `sil-<target with / as ->-<backend>` and
  `summary.md` becomes the job summary, also when checks fail.
  The two entries on the host build are the job `sil-host` and do not wait.
  The five suites in simavr do not run in CI; `compare` covers the same scenarios.
- `browser-build`, `browser-check`, `browser`: `make browser-check` in parts. The first builds core and page once; the
  second compares half of the lights in each of two entries (`browser/compare.mjs --part`), and runs the session and the page's tests in two
  more; the last fails unless all of them succeeded and every scenario, and one turbo with another LED per light, was compared exactly once. No other job waits
  for these: when Emscripten cannot be fetched, the firmware jobs still give their results. The traces of a difference are
  the artifacts `browser-traces-*`.
- `compare`: `asil compare` for `fireflies/lume-x1/attiny1616`,
  `hank/emisar-d3aa`, `hank/emisar-d4k-3ch`, `hank/emisar-d4s`, `hank/emisar-d4v2`, `hank/noctigon-dm11/boost`
  and `hank/emisar-d1v2/nofet`, with report and job summary. A difference beyond the limits fails the workflow.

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
accepts (`battery_incompatible` otherwise), `--led` one from `plant/leds/`
(`led_incompatible`). With another LED the light's own corrections from recordings no longer hold: the
lumens then rest on the LED's datasheet and an estimate for the optic ("Another LED" in [`plant/README.md`](plant/README.md)). A scenario file takes the same
choice as an optional block, `"plant": {"battery": "nimh-aa", "led": "nichia-519a-5000k-r9080",
"soc": 0.5, "ambient": 25}`; it then may not set `vbat` or `temp` but may change
`ambient`, and without it `asil run` behaves as before. `sensor_offset` (C, -10
to 10, default 0) in the block is for comparisons with one real light: the
error of its temperature sensor, added to `temp` but not to `plant.t_driver`.

Limits of the model:

- No brown-out. When the cell cannot carry the load, the boost hiccups at
  its undervoltage threshold and the MCU keeps running at any voltage; a
  real light may reset instead.
- The D3AA's boot-time weak-battery check (`detect_weak_battery` in the
  fork's `hwdef.c`) loads the cell and measures within a few milliseconds,
  inside one plant tick, so it reads the unloaded voltage and never sees
  the sag. Weak cells are caught later by the running low-voltage check.
- Parameters marked as estimates in the model files are not measured; the
  e2e tests check directions and orders (falls, rises, below), not values. The
  exception is the X4 Stellar's turbo, which is checked against a recording
  (`docs/hardware-checks/x4-stellar.md`).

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
patches in `suite/patches/` are changes to Anduril and carry its copyright. The
exponential function in `internal/plant/exp.hpp` follows the one of Go's library
and carries its notice (BSD).
