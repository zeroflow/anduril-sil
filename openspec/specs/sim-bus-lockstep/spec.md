# sim-bus-lockstep Specification

## Purpose

Defines the wire contract between a host firmware process and the simulator.
The simulator grants sim time explicitly and sets the inputs between grants.
The firmware reports every output change with its sim time. A run is
therefore deterministic and paced only by the simulator.

## Requirements

### Requirement: Line grammar shared with esphome-sil

Every message SHALL be one flat JSON object per line, under the esphome-sil
sim-bus line grammar: 4096-byte line limit, string and number values only,
a required `k` field, the same error classes. A decode error SHALL make the
receiver send `err` and close. A shared file of golden vectors SHALL pin the
grammar, and both the C and the Go codec SHALL pass it.

#### Scenario: Both codecs agree

- **WHEN** the C codec test and the Go codec test read the golden vector file
- **THEN** both accept every valid line with the same decoded fields and reject every invalid line with the listed error class

#### Scenario: Garbage closes the session

- **WHEN** the simulator receives a line that fails to decode
- **THEN** it sends `err` with the error class and closes the connection, and the firmware ends its run with reason `peer_error`

### Requirement: Session start

The simulator SHALL listen on a Unix socket whose path is passed to the
firmware at start-up. The firmware SHALL connect and send `hello` (protocol
version, target name, fork commit, channel count), one `chan` per channel,
and `sync`. The simulator SHALL answer with `welcome`, an `in` frame for
every input it has a value for, and `sync`. Before the first grant, the
firmware SHALL NOT advance sim time or execute firmware code.

#### Scenario: Handshake

- **WHEN** the D3AA firmware starts with the socket path of a listening simulator
- **THEN** the simulator receives `hello` with target `hank/emisar-d3aa` and the commit, followed by the channel manifest and `sync`, and the firmware is at sim time 0

#### Scenario: Protocol mismatch

- **WHEN** the firmware announces a protocol version the simulator does not support
- **THEN** the simulator answers `err` naming both versions and closes, and the firmware exits with a non-zero status

#### Scenario: No simulator

- **WHEN** the firmware cannot connect to the socket within the configured wall-clock limit
- **THEN** it exits with a non-zero status and a message naming the socket path

### Requirement: Time grants

The simulator SHALL grant time with `run` carrying a target sim time `until`
in microseconds. The firmware SHALL execute until its sim time reaches
`until` exactly, then send its output changes and `done` with `t` equal to
`until`. A delay or sleep that spans `until` SHALL pause there and continue
on the next grant. A `run` with `until` below the current sim time SHALL be
rejected with `err`.

#### Scenario: Grant ends inside a delay

- **GIVEN** the firmware is in a 10 ms busy-wait that started at 100 ms
- **WHEN** the simulator grants `run` until 105 ms, then until 120 ms
- **THEN** the first `done` reports 105 ms, the busy-wait ends at 110 ms during the second grant, and the second `done` reports 120 ms

#### Scenario: Grant size does not change behaviour

- **WHEN** the same scenario runs once with one grant per input change and once with 1 ms grants
- **THEN** the output changes and their sim times are identical in both runs

#### Scenario: Grant in the past

- **WHEN** the simulator sends `run` with `until` lower than the last `done`
- **THEN** the firmware answers `err` and closes

### Requirement: Inputs take effect at grant boundaries

Input changes (`in` frames) SHALL be sent only between a `done` and the next
`run`. They SHALL take effect at the sim time of the last `done`. The input
channels SHALL be `button` (0 released, 1 pressed), `vbat` (battery voltage in
volts) and `temp` (MCU temperature in degrees Celsius).

#### Scenario: Press at an exact time

- **GIVEN** the last `done` reported 8000 ms
- **WHEN** the simulator sends `in` `button` = 1 and then grants `run` until 8100 ms
- **THEN** the firmware sees the press edge at 8000 ms

### Requirement: Output changes carry sim time and keep order

The firmware SHALL send one `out` frame per change of an output channel,
with the channel's new value and the sim time of the change in
microseconds. Frames SHALL be sent in the order the changes happened, and
consecutive identical values SHALL NOT be repeated.

#### Scenario: Strobes reported in order

- **WHEN** the firmware sets and clears the same port bit with no time point in between
- **THEN** the trace contains both changes of that port's output register, in order, with the same sim time

### Requirement: Output channel set

The output channels SHALL be the target's register outputs
(`reg.<register>`, covering pin direction and level, pin control, PWM, DAC,
voltage reference, clock prescaler and ADC control), `sleep` (0 awake,
1 idle, 2 standby, 3 power-down) and the debug channels `dbg.state` and
`dbg.level`. An output whose PWM register an interrupt dithers SHALL be
reported as `pwm.<output>` with the level that the firmware dithers to,
instead of the register. The `chan` manifest SHALL list each one.

#### Scenario: Main LED on after a click

- **WHEN** the D3AA scenario clicks the button from standby
- **THEN** the trace contains `out` changes for the DAC data register (nonzero), the HDR pin (PD5 high) and the boost enable pin (PA6 high), each with its sim time

#### Scenario: Dithered PWM

- **WHEN** the D4K holds a constant level at which its interrupt alternates the PWM register between two values
- **THEN** the trace shows one value on `pwm.main2` for that level and no further changes while the level is held

#### Scenario: Aux colour

- **WHEN** the D3AA firmware shows an aux colour in its post-off voltage display
- **THEN** the output changes of the red, green and blue aux channels (port pins, or the PWM compare registers on a target that draws the display as PWM, such as the D3AA) match the colour the firmware selected, in write order

### Requirement: Run end is announced

When the firmware ends its run (reason `no_progress`, `wall_limit`, `reset`,
`peer_error` or `bye` on request), it SHALL first send its pending output
changes and an `end` frame with the reason and sim time. It SHALL then close
the connection and exit with a status code distinct for each reason. A `bye`
from the simulator SHALL end the run with reason `bye` and status 0.

#### Scenario: Orderly stop

- **WHEN** the simulator sends `bye` after a `done`
- **THEN** the firmware writes its EEPROM file, sends `end` with reason `bye`, closes and exits with status 0

### Requirement: Scenario driver produces a deterministic trace

The Go side SHALL provide a scenario driver. It takes timed input changes
and an end time, grants time up to each input change and to the end, and
writes a trace of one NDJSON line per input change, output change and run
end, with sim time. Two runs of the same scenario against the same build
SHALL produce byte-identical traces.

#### Scenario: D3AA click scenario twice

- **WHEN** the D3AA click scenario (battery 3.7 V, 25 C, erased EEPROM, clicks at 8000 ms and 10000 ms, end at 20000 ms) runs twice
- **THEN** the two trace files are byte-identical and show boot, power-down standby, the main LED on after the first click, and off plus standby after the second click

### Requirement: Debug channels

`dbg.state` SHALL carry the name of the UI's current state function as a
string, from a table generated at build time without changes to UI
sources. `dbg.level` SHALL carry the current ramp level, 0 when off. Each
SHALL be reported at the time point at which its value changes.

#### Scenario: State and level after a click

- **WHEN** the D3AA scenario clicks the button once from off
- **THEN** the trace shows `dbg.level` changing from 0 as the light turns on (within the level-setting delays of `set_level()`), reaching the memorized level, and `dbg.state` changing from `off_state` to `steady_state` once the click is complete

#### Scenario: Unnamed state

- **WHEN** the current state function is not in the build's state name table
- **THEN** `dbg.state` reports `unknown` and the run continues

### Requirement: Scenario environment block

A scenario file SHALL accept an optional `env` object with
`adc_noise_lsb` (sigma in ADC steps, at least 0) and `seed` (a
non-negative integer). With it, the scenario driver and `asil run` SHALL
start the firmware with that noise and seed. Without it, runs SHALL be as
before this change.

#### Scenario: Noisy scenario

- **WHEN** a scenario with `env: {adc_noise_lsb: 2, seed: 1}` runs twice
- **THEN** both traces are byte-identical, and they differ from the trace of the same scenario without `env`

#### Scenario: Invalid env

- **WHEN** a scenario has a negative `adc_noise_lsb`, a negative or fractional `seed`, or an unknown key in `env`
- **THEN** it fails validation with `invalid_scenario` and no firmware is started
