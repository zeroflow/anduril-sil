# anduril-sil sim-bus protocol, version 1 (lockstep)

The sim-bus connects one host firmware process (an Anduril target built by
`bin/build-host.sh` in the Anduril fork) to the simulator (Go,
`internal/bus`). The simulator owns sim time: it grants time explicitly,
and the firmware runs exactly up to the granted time. This file is the
contract. The line grammar and its golden vectors come unchanged from
esphome-sil; the session and the message set are new.

| Piece | Where |
|-------|-------|
| Go codec | `internal/bus/codec.go` (copied from esphome-sil) |
| Go lockstep session | `internal/bus/lockstep.go` |
| C codec (C99) | Anduril fork `arch/host/runtime/simbus_codec.{c,h}` |
| C bus client | Anduril fork `arch/host/runtime/bus.c` |
| Golden vectors, read by both codec tests | `protocol/vectors/frames.tsv` |
| Go test / C test | `internal/bus/codec_test.go` / fork `arch/host/test/test_codec.c` (`make test-c`) |

The protocol is internal while anduril-sil is `0.x`: it may change, but only
together with both codecs and the vectors.

## Transport

- A Unix stream socket. The simulator creates it in a fresh temporary
  directory with mode 0700 and passes its path to the firmware as
  `--bus PATH`. A socket path is at most 107 bytes (`sun_path`).
- The simulator listens, the firmware connects. The firmware retries until
  its wall-clock limit (`--wall-limit`, default 60 s) and then exits with
  status 1 and a message that names the path.
- One firmware process belongs to one session. There is no reconnect: the
  supervisor restarts the firmware.

## Line grammar

One message is one line: a flat JSON object terminated by `\n`.

- A line is at most **4096** bytes including the newline (4095 bytes of content). The length is checked before anything is parsed.
- Between tokens only the ASCII space (0x20) may appear; tabs, carriage returns and every other byte are errors. Spaces before the opening brace and after the closing brace are allowed.
- Keys match `^[a-z][a-z0-9_]*$` and are unique within the line.
- Values are **strings** or **numbers**. There are no booleans (send 0 or 1), no `null`, no arrays and no nested objects.
- Strings contain printable ASCII (0x20 to 0x7E). The only escapes are `\"` and `\\`. Every other backslash sequence (`\n`, `é`, `\/`) is an error, and so is any control byte, DEL (0x7F) or byte >= 0x80 (no UTF-8).
- Numbers follow the JSON grammar `-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?`: no leading `+`, no leading zeros, no `1.` or `.5`, at most 32 characters, and the value must be inside the float32 range (`1e39` is an error).
- `k` (the message kind) is required, is a non-empty string, and may appear at any position. Encoders emit `k` first and no spaces at all.
- A decoder never recurses: a `{` or `[` where a value is expected is rejected as `nested` without descending.

### Error classes

Both decoders return the first problem found while scanning left to right, named by one of these classes (they are the `invalid` rows of the vectors, and `DecodeError.Class` / `simbus_err_name()` use the same lowercase words):

| Class | Meaning |
|-------|---------|
| `empty` | zero-length line |
| `too_long` | more than 4095 bytes of content |
| `not_object` | no leading `{`, or a structural token (`:` `,` `}`, closing quote) is missing or the line ends early |
| `nested` | an object or array as a value |
| `bad_key` | a key that is not `[a-z][a-z0-9_]*`, is empty, is unquoted, or a trailing comma |
| `bad_value` | a value that starts with anything other than a quote, a brace/bracket or a number character (`true`, `null`, `NaN`) |
| `bad_escape` | a backslash followed by anything but `"` or `\`, or at the end of the line |
| `bad_char` | a control character, DEL or a byte >= 0x80 inside a string |
| `dup_key` | the same key twice |
| `missing_k` | no `k` key (including `{}`) |
| `bad_k` | `k` is not a string, or is the empty string |
| `bad_number` | a number that breaks the grammar, is longer than 32 characters or is out of float32 range |
| `trailing` | anything but spaces after the closing brace |

Checks run in this order: length, structure and values while scanning, the end of the line (`trailing`), then `missing_k` / `bad_k`.

**A decode error closes the connection.** A side that receives a bad line first sends `err` (below) and then closes; it does not skip the line and read on. Both the firmware runtime and the Go session do this.

## Numbers

- Channel values (`v`) are **float32** on both sides. Go reads the wire value with `strconv.ParseFloat(raw, 32)` (`Frame.GetF32`), C with `strtof`. The two roundings agree.
- `Frame.GetNum` in Go re-expresses that float32 as its shortest decimal at float64 (`0.4` reads as exactly `0.4`, not `0.4000000059604645`), so exact comparisons against the commanded decimal hold downstream.
- Integers (`t`, `proto`, `chans`) are int64 on both sides and written without fraction or exponent.
- Encoders write floats with the shortest round-trip form: Go `strconv.FormatFloat(float64(float32(v)), 'g', -1, 32)`, C the shortest `%.Ng` that reads back as the same float32 (`simbus_codec.c`). The notation can differ between the two for some magnitudes (`1.2345679e+08` against `123456792`, `1e-04` against `0.0001`) while the digits agree. For that reason the vectors compare **decoded values**, and only a restricted set (`0`, `0.4`, `-0.5`, `1234.5`, `1e+06`, `65536`, `1e-05`, int64 timestamps) is pinned byte for byte.
- An encoder never emits NaN or Inf: a non-finite value (or, in Go, a float64 outside the float32 range) leaves the field out of the frame.
- An encoder writes any byte of a string outside 0x20 to 0x7E as `?`, so it cannot produce a line the peer rejects.

## Messages

| From | `k` | Fields |
|---|---|---|
| fw | `hello` | `proto` (int, 1), `name` (string, target, e.g. `hank/emisar-d3aa`), `commit` (string, fork commit), `chans` (int N) |
| fw | `chan` × N | `ch`, `dir` (`in`/`out`), `type` (`f32`, or `str` for a string output) |
| fw | `sync` | `t` (int, 0) |
| sim | `welcome` | `proto` (int, 1), `t` (int, 0) |
| sim | `in` × K, `sync` | snapshot of the inputs: `ch`, `v`, `t`; then `sync` `t` |
| sim | `run` | `until` (int, µs of sim time) |
| sim | `in` | `ch`, `v`, `t` (only between `done` and `run`) |
| fw | `out` | `ch`, `v` (or `s`, string, on a `str` channel), `t` (int, µs of sim time of the change) |
| fw | `done` | `t` (int) = `until` |
| fw | `end` | `reason` (string), `t` (int) |
| either | `err` | `msg` (string); the sender closes right after |
| sim | `bye` | none |

## Session

1. The firmware connects and sends `hello`, then one `chan` per channel
   (outputs first, in manifest order, then inputs), then `sync` `t` 0.
2. The simulator checks `proto`. On a mismatch it answers `err`
   (`proto mismatch: sim 1, firmware N`) and closes; the firmware ends with
   `peer_error` and a non-zero status.
3. The simulator answers `welcome`, one `in` frame for every input it has
   a value for, and `sync`.
4. The firmware is at sim time 0 and has run no firmware code. It waits for
   the first `run`.

## Grants

- `run` `until` grants sim time up to `until` microseconds. The firmware
  runs until its sim time reaches `until` exactly. It then sends the `out`
  frames of every change since the last `done`, and `done` with `t` =
  `until`.
- A busy-wait delay or a sleep that spans `until` pauses there and
  continues in the next grant. Firmware code between two time points takes
  no sim time, and a grant boundary is always a time point.
- `until` may equal the current time (a zero-length grant: the firmware
  answers `done` at once). A `run` with `until` below the last `done` is
  rejected: the firmware sends `err` and ends with `peer_error`.
- Wire times are integer microseconds. Inside the firmware sim time is
  1/7.68 GHz, so `until` × 7680 is exact, and an `out` frame's `t` is the
  change time rounded down to a microsecond. Order is the stream order, so
  sub-microsecond ordering is never lost.

## Inputs

`in` frames are sent only between a `done` and the next `run` (and in the
snapshot). They take effect at the sim time of the last `done`, in the
order they arrive. Because inputs change only at grant boundaries, the
output changes and their times do not depend on how the simulator splits
time into grants.

| Channel | Meaning |
|---|---|
| `button` | e-switch, `0` released, `1` pressed |
| `vbat` | battery voltage in volts (default 3.7) |
| `temp` | MCU temperature in degrees Celsius (default 25) |

An `in` frame for an unknown channel is ignored.

## Outputs

One `out` frame per change of an output channel, with the new value and
the sim time of the change. Frames are in the order the changes happened;
an identical consecutive value is not sent again. Several writes between
two time points are separate changes with the same `t` (port strobes,
for example).

| Channel | Meaning |
|---|---|
| `reg.<sfr>` | a register of the target, lowercase SFR name: pin direction and level (`reg.porta_dir`, `reg.porta_out`, ...), pin control (`reg.porta_pin0ctrl`, ...), aux PWM (`reg.tca0_split_*`), DAC (`reg.dac0_ctrla`, `reg.dac0_data`), voltage references (`reg.vref_dac0ref`, `reg.vref_adc0ref`), clock prescaler (`reg.clkctrl_mclkctrlb`), ADC control (`reg.adc0_ctrla`, `reg.adc0_muxpos`). The value is the register value. On the attiny1634 the names are those of its registers (`reg.ddra`, `reg.porta`, `reg.puea`, `reg.icr1`, `reg.clkpr`, `reg.admux`, ...). |
| `pwm.<name>` | the level that an interrupt dithers a PWM output to (delta-sigma), in the firmware's own scale. Reported in place of the PWM register, which changes thousands of times per second. Emulated targets only. |
| `sleep` | `0` awake, `1` idle, `2` standby, `3` power-down. Entry into and exit from standby and power-down are reported; idle sleeps (every main-loop pass with `USE_IDLE_MODE`) are not. |
| `dbg.state` | type `str`: the name of the UI's current state function (`off_state`, `steady_state`, `lockout_state`, ...), `unknown` for one outside the build's table. Firmware builds only, not the fake firmware. |
| `dbg.level` | the current ramp level (`actual_level`), 0 when off. Firmware builds only. |
| `dbg.voltage`, `dbg.temperature` | the firmware's own readings: battery voltage in 1/50 V, temperature in °C. Emulated targets only. |

The register list is data (fork: `arch/host/mcu/<mcu>_outputs.def`; emulated
targets: `backend/simavr/`);
the `chan` manifest tells the simulator what a target reports. Values are
f32, exact up to 2^24. The debug channels are sampled when the firmware
hands control to the runtime, so a change carries the sim time of the code
that made it. In a trace a string channel's line has `"s"` in place of
`"v"`: `{"t":8390789,"k":"out","ch":"dbg.state","s":"steady_state"}`.

## Run end and exit codes

When the firmware ends its run, it sends its pending `out` frames and
`end` with the reason and sim time, closes the connection and exits:

| reason | status | trigger |
|---|---:|---|
| `bye` | 0 | `bye` from the simulator |
| `error` | 1 | runtime fatal (bad EEPROM or flash access, invalid arguments) |
| `peer_error` | 2 | decode error, `err` received, unexpected EOF, `run` into the past |
| `wall_limit` | 3 | wall time between two time points exceeds `--wall-limit` |
| `no_progress` | 4 | 10 s of sim time without a main-loop pass or a non-idle sleep (host builds) |
| `reset` | 5 | the firmware requested a software reset, or its watchdog reset the chip |
| `crash` | 6 | the AVR code left its image (emulated targets) |
| `dead_sleep` | 7 | sleep with interrupts off, which nothing can end (emulated targets) |

`bye` from the simulator ends the run with reason `bye` and status 0; the
EEPROM file (`--eeprom`) is current at every end because every write goes
through to it at once.

**A decode error closes the session.** The receiving side sends `err`
with the error class and closes; the firmware then ends with
`peer_error` (status 2).

## Limits and robustness

- 4096 bytes per line, 32 characters per number, no recursion.
- The socket lives in a 0700 directory; only the user's own processes can
  connect. The protocol has no authentication beyond that.
