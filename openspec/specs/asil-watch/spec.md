# asil-watch Specification

## Purpose

The live event stream of an instance, so that a person or a script can follow
what the simulated light does, in the same line format as scenario traces.

## Requirements

### Requirement: Stream format

`asil watch [NAME]` SHALL write NDJSON to stdout: one JSON object per line,
each with sim time `t` in µs, kind `k` and a sequence number `seq` that
increases by one per event of the instance. It is the one command that does
not print a single JSON value. A failure before the stream starts SHALL
print the usual error object and exit with its class.

#### Scenario: Not running

- **WHEN** `asil watch ghost` runs and `ghost` is not live
- **THEN** stdout holds one error object with `not_running` and the exit status is 1

### Requirement: Snapshot first

The first line SHALL be a `snapshot` with the same fields as `asil status`
and the `seq` of the last event it includes. Every later line SHALL have a
greater `seq`, so that no change is lost or shown twice between snapshot
and stream.

#### Scenario: Watch joins a running instance

- **GIVEN** a realtime instance that has run for a while
- **WHEN** `asil watch` starts
- **THEN** the first line has `k` `snapshot` with the current outputs, and the next event line has `seq` equal to the snapshot's `seq` plus one

### Requirement: Event kinds

The stream SHALL carry these kinds: `in` and `out` (`ch`, `v`) in the
scenario trace's layout, for every input and output change, in the order
they happened, with their sim times; `boot` when a firmware process
completes its handshake (boot count, target, commit); `end` when the
firmware ends its run (`reason`, `status`); `phase` when the instance phase
changes. The inputs of the handshake snapshot SHALL appear as `in` events
at the boot's sim time.

#### Scenario: Click shows up

- **GIVEN** `asil watch` running on a manual D3AA instance in standby at 8000 ms
- **WHEN** `asil press 1C` and then `asil step 1s` run
- **THEN** the stream shows `in button 1` at 8000000 and `in button 0` at 8060000, followed by `out` changes that include a nonzero `reg.dac0_data`, all in sim-time order

### Requirement: Filtering and count

`--kind K1,K2` SHALL limit the stream to those kinds (the snapshot is
always sent). `--ch PATTERN` SHALL limit `in` and `out` events to channels
that match the shell-style pattern. `--count N` SHALL end the stream after
N events that pass the filter, not counting the snapshot.

#### Scenario: Only the DAC

- **WHEN** `asil watch --kind out --ch 'reg.dac0_*' --count 2` runs and the light is clicked on
- **THEN** after the snapshot exactly two lines arrive, both `out` events for channels starting with `reg.dac0_`, and the command exits 0

### Requirement: Slow readers and stream end

A slow reader SHALL not slow down the instance. When a reader falls behind,
the dropped events SHALL be replaced by one `lagged` line with the number
of dropped events. When the instance stops, the stream SHALL end with a
`stopped` line and exit status 0. If the connection breaks without a
`stopped` line, the command SHALL exit 2 with `control_unreachable` written
to stderr.

#### Scenario: Down ends the stream

- **GIVEN** `asil watch a` running
- **WHEN** `asil down a` runs
- **THEN** the last line of the stream has `k` `stopped` and the watch exits 0

#### Scenario: Concurrent watchers

- **WHEN** 16 watchers are attached and a 17th `asil watch` starts
- **THEN** the 17th fails with `too_many_streams`, exit status 2, and the 16 keep streaming
