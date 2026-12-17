# Design

## Context

See proposal.md for the motivation. The starting point is the spike in
`spike/host-build/`, which works: the header rewrite (`tools/rewrite_header.py`),
the libc stand-ins (`include/`), the time model and peripherals
(`harness/harness.c`, about 500 lines), two hook patches, and the D7
scenario. Its findings are in `spike/host-build/FINDINGS.md`. This design
takes that code into a maintained form and changes it only where the spike
recorded a gap.

Constraints from the environment:

- `~/anduril` is the maintainer's working checkout (branch
  `fix-aux-voltage-hysteresis`, untracked `openspec/`). It has remotes
  `origin` (ToyKeeper on GitHub) and `gitea` (`zeroflow/anduril`).
  `trunk` = `gitea/trunk` = `71fe301`.
- There is no avr-gcc on the host. The Docker image `anduril-build:latest`
  has avr-gcc 14.3.0 (working dir `/src`).
- Host toolchain: gcc 14.2, Go 1.27, Python 3. There is no valgrind.
- `anduril-sil` is not a git repository yet.

Requirements are in `specs/host-firmware-build`, `specs/mcu-runtime` and
`specs/sim-bus-lockstep`.

## Goals / Non-Goals

**Goals:**

- A fork layout that keeps every host-only file under `arch/host/` and
  `bin/build-host.sh`, and touches shared files only at the hook sites.
- A single-threaded firmware process in which all bus I/O happens inside
  time points, so no threads, coroutines or signals are needed.
- Register side effects at the granularity of single writes, without
  editing Anduril sources.
- A Go side small enough to be replaced by the `asil` engine in the next
  change, without changing the wire contract.

**Non-Goals:**

- Running several targets or MCU families. The structure has to allow it,
  but only avr32dd20 and D3AA are built and tested.
- Wall-clock pacing (x1 playback). The next change adds it on the
  simulator side, using the same grants.
- Reconnect after a simulator restart. A firmware process belongs to one
  session; the supervisor in the next change restarts it.

## Decisions

### D1. Fork in a separate clone, branch `sil-host` from `trunk`

Clone `~/anduril` to `~/anduril-fork` (remote `gitea` set to
`zeroflow/anduril`) and create `sil-host` from `71fe301`. Copy the
gitignored DFP (`arch/dfp/avrdd/`) from `~/anduril`. Layout:

```
arch/host/
  include/avr/*.h, util/delay_basic.h   libc stand-ins (from spike include/)
  gen/rewrite_header.py                 D1+D2 of the spike, per MCU family
  runtime/                              time, scheduler, peripherals, io hooks,
                                        eeprom, flash, simbus codec + client, main
  mcu/avr32dd20.c, avr32dd20_outputs.def  family-specific peripheral model
  test/                                 C unit tests (runtime, codec)
bin/build-host.sh <target> [--ubsan] [--out DIR]
fsm/main.h, fsm/main.c, hw/hank/emisar-d3aa/hwdef.c   hook sites only
```

- **Alternative: a worktree of `~/anduril`.** Rejected: it adds a branch
  and worktree metadata to the maintainer's checkout. A clone shares
  nothing.
- **Alternative: keep patches in anduril-sil** (the spike's way). Rejected
  by the maintainer: the hooks should be upstream-friendly code in the
  fork.

The real `arch/avr32dd20.c` and `hwdef.c` still compile. `arch/host` only
replaces what avr-libc and the silicon provide. `MCUNAME` stays
`avr32dd20`, so `arch/mcu.h` picks the real family code.

### D2. Per-write side effects via TSan volatile callbacks

The firmware TU is compiled with `-fsanitize=thread --param
tsan-distinguish-volatile=1 --param tsan-instrument-func-entry-exit=0`.
The runtime TU is compiled without it, and the link uses no
`-fsanitize=thread`, so libtsan is never linked. The runtime defines
`__tsan_init`, `__tsan_{read,write}{1,2,4,8,16}` (and the unaligned
variants) as empty functions. It gives `__tsan_volatile_{read,write}N`
meaning for addresses inside `fake_io`.

The callback runs **before** the access and does not see the value. Writes
are therefore committed one access late: a write callback commits the
previous pending write (whose value is now in memory) and records its own
address as pending. A read callback commits first, so a read after a
strobe sees the strobe's effect. Every time point and every return to the
bus commits as well. This was checked in a scratch build with gcc 14:
`OUTSET 1, OUTSET 2, OUTCLR 1` gives OUT `01`, `03`, `02`, and a later read
of OUT returns `02`.

Commit semantics (avr32dd20): `PORTx.DIRSET/DIRCLR/DIRTGL/OUTSET/OUTCLR/OUTTGL`
update `DIR`/`OUT` and read back 0. `VPORTx.DIR/OUT` and `PORTx.DIR/OUT` are
one register at two addresses, so a commit mirrors the value to the other
address. `PORTx.INTFLAGS`, `VPORTx.INTFLAGS`, `RTC.PITINTFLAGS` and
`ADC0.INTFLAGS` are write-1-to-clear: the runtime keeps the real flag state
and rewrites memory. Writing `ADC0.COMMAND` with `STCONV` set starts a
conversion. `RSTCTRL.SWRR` ends the run. Every commit to a register in the
output list (D5) is compared with its last reported value.

Read callbacks on the switch input (`VPORTA.IN`/`PORTA.IN`) count polls
without a time point. With more than 3, time jumps to the next event, as
`host_read_switch()` did in the spike. This replaces the spike's
force-included switch block (`host_switch.h`), so the hwdef's own
`SWITCH_*` definitions stay in effect.

- **Alternative: page protection plus a SIGSEGV handler.** It sees values,
  but it needs instruction decoding or single-stepping per access, and it
  is fragile under sanitizers. Fallback only.
- **Alternative: fork hooks in `arch/*.c` around strobe writes.** The
  hooks would be invasive, they would differ per MCU family, and new
  firmware code could bypass them.
- **Trade-off:** TSan and ASan cannot instrument the same TU. The firmware
  TU loses ASan; see Risks.

### D3. Lockstep: the bus lives inside time points

The runtime keeps the spike's time base: a `uint64_t` in units of
1/7.68 GHz, which is exact for every CPU clock and for 32.768 kHz. One
function `advance_to(t)` moves time, delivers due peripheral events and
ISRs, and is called from `_delay_loop_2`, `sleep_cpu`, `HOST_SPIN`,
`HOST_IDLE` and the switch-poll spin.

The grant limit `until` is part of the scheduler. When the next event or
the end of a delay lies beyond `until`, `advance_to` moves to `until`,
commits pending writes, flushes the queued `out` frames, sends `done`, and
blocks reading the socket. While blocked it applies `in` frames at the
current time and returns to time-keeping on the next `run`, with the rest
of the delay still to go. `bye` and errors unwind through the run-end path
(D7). Because inputs change only here, the firmware's behaviour does not
depend on where the grants fall (spec scenario "Grant size does not change
behaviour").

Wire times are integer microseconds: `until` × 7680 is exact. An `out`
frame's `t` is the change time rounded down to a microsecond. Order is the
stream order, so sub-microsecond ordering is never lost.

Startup: `main()` (host) parses the arguments, connects, runs the
handshake, and blocks for the first `run` before it calls
`anduril_main()` (the renamed entry, `-Dmain=anduril_main`). Firmware code
therefore runs only inside a grant.

- **Alternative: tick-and-done as in `docs/initial-idea.md`** (the
  simulator sends `tick`, the firmware runs until idle). Rejected by the
  spike: time inside the firmware advances in delays and sleeps that are
  far finer than the tick (ADC every 80 µs, smooth steps every 10 ms,
  blinks). Only the firmware side knows the next event. The simulator
  still owns the pacing because it chooses `until`.
- **Alternative: firmware on its own thread with a condition variable.**
  Rejected: it brings threads into sanitized firmware code for no gain.

### D4. Protocol: esphome-sil grammar, new message set, version 1

`protocol/PROTOCOL.md` in anduril-sil is the contract. The line grammar
section and the `frames.tsv` grammar vectors are copied verbatim from
esphome-sil. Messages:

| From | `k` | Fields |
|---|---|---|
| fw | `hello` | `proto` 1, `name` (target), `commit`, `chans` |
| fw | `chan` × N | `ch`, `dir` (`in`/`out`), `type` `f32` |
| fw | `sync` | `t` |
| sim | `welcome` | `proto`, `t` 0 |
| sim | `in` × K, `sync` | snapshot of the inputs |
| sim | `run` | `until` (µs, int) |
| sim | `in` | `ch`, `v` (only between `done` and `run`) |
| fw | `out` | `ch`, `v`, `t` (µs, sim time) |
| fw | `done` | `t` = `until` |
| fw | `end` | `reason`, `t` |
| either | `err` | `msg`; the sender closes |
| sim | `bye` | none |

There is no dedupe inside a snapshot and no reconnect (Non-Goals). The
protocol is internal while anduril-sil is `0.x`. The C codec is a C99 port
of `sim_protocol.h` (the C++ header with no ESPHome includes) and keeps its
error classes. The Go codec is `internal/bus/codec.go`, copied unchanged
apart from the package path.

### D5. Output channels from a per-family list

`arch/host/mcu/avr32dd20_outputs.def` lists `X(name, addr, width)` for:
`PORTA/C/D.DIR`, `.OUT`, `.PIN0CTRL..PIN7CTRL` (the aux "low" mode uses
pull-ups), `TCA0` control and compare registers (split mode, aux PWM),
`DAC0.CTRLA`, `DAC0.DATA`, `VREF.DAC0REF`, `VREF.ADC0REF`,
`CLKCTRL.MCLKCTRLB`, `ADC0.CTRLA`, `ADC0.MUXPOS`. Channel names are
`reg.` plus the lowercase SFR name (`reg.porta_out`, `reg.dac0_data`).
`sleep` is synthetic. Values are the register value as an f32, which is
exact up to 2^24.

The list is data, so adding a register needs no protocol change, and the
`chan` manifest tells the simulator what a target reports. Named signals
(`led.main`, `aux.rgb`) are derived in the plant model (P2), not in the
firmware.

### D6. Go side: codec, lockstep server, scenario driver

```
go.mod                       module github.com/zeroflow/anduril-sil
internal/bus/                codec.go (copied), lockstep.go (server + session)
internal/scenario/           scenario JSON, driver, NDJSON trace writer
cmd/asil-drive/              dev runner: -fw BIN -scenario FILE -trace FILE
protocol/PROTOCOL.md, protocol/vectors/frames.tsv
e2e/                         go tests that build/run the D3AA firmware
```

`bus.Session` exposes `Start(ctx, cmd)` (listen on a socket in a 0700
temporary directory, spawn the firmware with `--bus PATH`, and complete the
handshake), `Set(ch, v)`, `RunUntil(t) ([]Out, error)`, and
`Stop() (End, error)`. The scenario driver sets the initial inputs, grants
time up to each timed input change and to the end time, and writes the
trace. One NDJSON line per event:
`{"t":…,"k":"in"|"out"|"end","ch":…,"v":…}`, `t` in µs, with the keys in a
fixed order. `done` is not traced, so the trace does not depend on the
grant size.

The esphome-sil `bus.Server` (takeover, hello deadline, reconnect queue)
is not copied: the lockstep session is strictly request/response and has
one connection. The next change can wrap `Session` in its engine.

### D7. Run end and exit codes

| reason | status | trigger |
|---|---:|---|
| `bye` | 0 | `bye` from the simulator |
| `error` | 1 | runtime fatal (bad flash read, invalid args) |
| `peer_error` | 2 | decode error, `err` received, unexpected EOF, past `until` |
| `wall_limit` | 3 | wall time between two time points > limit (`--wall-limit`, default 60 s) |
| `no_progress` | 4 | 10 s sim time without a main-loop pass or a non-idle sleep |
| `reset` | 5 | `RSTCTRL.SWRR` |

The run-end path commits pending writes, flushes `out` frames, sends
`end`, and exits. The wall-limit check runs from a `SIGALRM` that is
re-armed at each time point. The handler only sets a flag and writes
`end` with `write(2)`, because a firmware stuck in a spin never reaches
another time point.

### D8. EEPROM and flash

- `--eeprom FILE`: the file is read at start (absent = all `0xFF`,
  EEPROM_SIZE bytes) and written through on every byte write, so every
  end reason, crashes included, leaves it current. EEPROM writes are rare
  (config save), so write-through costs nothing.
- Flash image: 32 KiB filled by a fixed xorshift32 seed. Integer-address
  `pgm_read_byte` reads from it (`_Generic`, as in the spike). The bytes
  are not the real hex; only determinism matters for `pseudo_rand()`.

### D9. Builds and the AVR identity check

- `anduril.lock` in anduril-sil: `repo = ~/anduril-fork` (overridable with
  `ANDURIL_DIR`) and `commit = <sha>`. `bin/build-fw.sh TARGET [--ubsan]`
  exports the commit with `git archive` into
  `build/<sha>/<target>[-ubsan]/src`, copies the DFP, and runs the fork's
  `bin/build-host.sh`. It is skipped when the binary is newer than the
  lock. This keeps the spec rule that the build never touches a checkout.
- The UBSan variant adds `-fsanitize=undefined -fno-sanitize-recover=all`
  to both TUs.
- `bin/check-avr-identical.sh TARGET`: archives `71fe301` and the lock
  commit, builds each with `./make <target>` inside
  `docker run --rm -v DIR:/src anduril-build:latest`, and compares the
  hex files.

### D10. anduril-sil repository

`git init` with the branch model of the other projects (`main` ←
`claude/main` ← `claude/feature-*`). Commits use the `claude: ` prefix.
Generated output (`build/`, traces) is ignored. Creating a gitea remote
and pushing are maintainer checkpoints, as are pushes of `sil-host`.

## Risks / Trade-offs

- [The firmware TU loses ASan, because TSan instrumentation and ASan
  exclude each other] → The runtime TU gets ASan in its own unit tests,
  driven by a fake firmware. The firmware TU keeps UBSan. The spike's
  ASan run of the same firmware sources was clean. An ASan variant that
  drops D2 (no strobe semantics) remains possible if a memory bug is
  suspected.
- [A gcc version could change or drop `tsan-distinguish-volatile`] → The
  build checks with `nm` that the firmware object references
  `__tsan_volatile_write1`, and fails with a clear message otherwise.
  Fallback: page protection (D2 alternative).
- [One-access-late commit misses a write that no later access, time point
  or bus return follows] → Not possible: the run-end path commits too.
  The commit order equals the write order by construction.
- [Switch-poll spin detection (>3 polls) misfires on code that polls the
  pin several times on purpose] → Same threshold as the spike, where the
  D7 scenario matched hardware expectations. The poll count resets at
  every time point.
- [`reg.*` channels are many and noisy (PINnCTRL, MUXPOS toggles)] →
  Dedupe of identical values. The output list is data and can shrink
  without a protocol change. Trace size is checked in the e2e test as
  information only.
- [Exit by signal handler on `wall_limit`] → Only async-signal-safe calls
  (`write`, `_exit`); the EEPROM file is already current because of
  write-through.

## Migration Plan

1. Build the fork branch and anduril-sil side by side. `spike/host-build/`
   stays as the reference until the e2e checks pass with the new code.
2. Once this change is archived, delete `spike/host-build/` (its evidence
   lives on in the archived spike change and the git history).
3. Rollback: the AVR build is byte-identical (spec), so dropping the branch
   affects nothing outside SiL.

## Open Questions

- Whether ToyKeeper would take `arch/host` and the hooks upstream. This
  does not affect the design: everything is additive behind defaults.
- The exact `reg.*` list for other avr32dd20 targets (Lume X1 uses the
  same DAC/HDR scheme). It is data, extended when those targets arrive (P3).
