# Proposal

## Why

The spike `spike-host-build-d3aa` (archived 2026-12-17, evidence in
`spike/host-build/FINDINGS.md`) answered Go on all four criteria. The real
Anduril sources for `hank/emisar-d3aa` compile on x86, boot, and run a click
scenario in deterministic virtual time with two small fork hooks. It also
found what the throwaway harness cannot carry into the bench:

- Register writes with side effects (`OUTSET`/`OUTCLR`, write-1-to-clear)
  collapse in a plain memory mock, so aux and button LED behaviour is not
  trustworthy yet.
- The harness is a single C program with a hard-coded scenario. No other
  process can drive it.
- The hooks and host headers live as patches in a scratch export, not in a
  place that a CI job or a second developer can build from.

P1 of `docs/initial-idea.md` needs a firmware process that the simulator can
drive step by step. This change builds that firmware side, plus the smallest
Go counterpart that proves the lockstep end to end. The `asil` instance, CLI
and `watch` skeleton follows in a separate change.

## What Changes

- **Anduril fork branch `sil-host`** on gitea `zeroflow/anduril`, based on
  `trunk` @ `71fe301`. It holds the host arch: libc stand-ins, the
  build-time device header rewrite with layout asserts, the MCU runtime
  (time model, peripherals, ISR delivery), the sim-bus C client, the
  `HOST_SPIN()`/`HOST_IDLE()` hooks with no-op defaults, and
  `bin/build-host.sh <target>`. AVR builds stay byte-identical.
- **Per-write register side effects** through gcc's TSan instrumentation
  (`-fsanitize=thread --param tsan-distinguish-volatile=1`) and a small
  custom runtime, with no libtsan and no change to the sources. Port
  strobes, write-1-to-clear flags and `STCONV` take effect in write order.
- **Lockstep sim-bus**: the esphome-sil line grammar, with a new session
  and message set. The simulator grants time with `run` up to a sim time.
  The firmware runs to that time, reports changed outputs with their sim
  timestamps, and answers `done`. Inputs (button level, battery voltage,
  temperature) take effect at grant boundaries.
- **anduril-sil Go module** (`github.com/zeroflow/anduril-sil`) with the
  codec, a lockstep bus server and a scenario driver. The codec and its
  golden vectors are copied from esphome-sil (`internal/bus`,
  `protocol/vectors`) and adapted. `internal/clock`, `internal/apperr` and
  the CLI come with the `asil` change. A pinned fork commit
  (`anduril.lock`) and a build script turn it
  into a firmware binary.
- **End-to-end checks**: the spike's D7 scenario (boot, standby, click to
  level 50, click to off) runs over the socket from Go. Two runs give
  byte-identical traces. The aux RGB pins follow the colour the firmware
  sets, which the spike could not check.
- The throwaway `spike/host-build/` stays in place until this change is
  archived; it is then deleted.

Out of scope: `asil` instance/supervisor/CLI/`watch`/web (next change);
plant models (battery, thermals, driver transfer functions: P2); other
targets and MCU families; GitHub Actions; tailcap power cycling;
`Config` packing for EEPROM exchange with hardware; the state-name debug
channel.

## Capabilities

### New Capabilities

- `host-firmware-build`: turning a pinned Anduril fork commit and a target
  into a host executable: header rewrite and layout proof, libc stand-ins,
  fork hooks, and what must stay unchanged for AVR builds.
- `mcu-runtime`: the simulated avr32dd20 inside the firmware process:
  virtual time, clock and PIT, ADC, pin change interrupts, ISR delivery,
  per-write register side effects, sleep, spin and idle handling, EEPROM
  persistence, and how a run ends.
- `sim-bus-lockstep`: the wire contract between the firmware and the
  simulator: line grammar, session, `run`/`done` time grants, input and
  output channels, and their determinism guarantees.

### Modified Capabilities

None (no specs exist yet).

## Impact

- **Anduril fork** (`~/anduril`, remote `gitea`): new branch `sil-host`
  with `arch/host/`, `bin/build-host.sh`, and two hook sites
  (`fsm/main.c`, `hw/hank/emisar-d3aa/hwdef.c`) plus defaults in
  `fsm/main.h`. The working tree's current branch
  (`fix-aux-voltage-hysteresis`) is not touched: the work happens in a
  separate clone, `~/anduril-fork`. Pushing to gitea is a maintainer checkpoint.
- **anduril-sil**: becomes a git repo and a Go module (`go.mod`,
  `internal/`, `protocol/`, `e2e/`, `anduril.lock`, `bin/build-fw.sh`).
  It does not depend on esphome-sil at build time.
- **Tooling**: host gcc 14 (TSan instrumentation, UBSan), Python 3 (header
  rewrite), Go 1.27. No avr-gcc needed for the host build. The AVR
  byte-identity check needs avr-gcc and the DFP, which `~/anduril` already
  has.
- **Consumers**: the next change (`asil` skeleton) builds on the
  `sim-bus-lockstep` contract and the scenario driver.
