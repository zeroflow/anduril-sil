# asil-sim-control Specification

## Purpose

How a live instance moves sim time and takes inputs: a real-time mode for
watching and clicking a light like the real one, and a manual mode in which
the same command sequence always gives the same outputs.

## Requirements

### Requirement: Time modes

An instance SHALL run in one of two time modes, chosen at `up` and fixed
for its life. In `realtime` mode (the default), sim time SHALL advance in
step with wall time multiplied by `--speed` (default 1, range 0.01 to 1000).
`asil speed` SHALL change that factor while the instance runs, `asil pause`
SHALL stop sim time and `asil resume` SHALL let it go on from there.
In `manual` mode (`up --manual`), sim time SHALL advance only through
`step` and `press`.

#### Scenario: Manual stands still

- **GIVEN** an instance started with `--manual`
- **WHEN** two `asil status` calls run 2 s of wall time apart with no other command
- **THEN** both report the same sim time

#### Scenario: Real time at speed 10

- **GIVEN** an instance started with `--speed 10`
- **WHEN** 1 s of wall time passes
- **THEN** sim time has advanced by about 10 s

#### Scenario: Pause

- **GIVEN** a `realtime` instance
- **WHEN** `asil pause` runs, 2 s of wall time pass, and `asil resume` runs
- **THEN** sim time goes on from where it stood, and the pause counts as no lag

### Requirement: Real-time lag is reported

In `realtime` mode, when the firmware cannot keep up with the requested
speed, sim time SHALL fall behind rather than skip. Status SHALL report how
far sim time lags behind its wall-time target. The lag SHALL not grow
without bound: after it exceeds a fixed limit, the target is moved and the
skipped wall time is counted in status.

#### Scenario: Speed too high

- **GIVEN** an instance started with `--speed 1000`
- **WHEN** the firmware runs slower than 1000 times real time
- **THEN** status reports a nonzero lag, and outputs keep their order and sim times

### Requirement: Step

`asil step DURATION` SHALL advance sim time by DURATION (Go duration
syntax, greater than zero, at most 24 h) and return when the firmware has
run that far. The result SHALL report the new sim time and the number of
output changes in the step. In `realtime` mode, `step` SHALL fail with
`wrong_mode` unless the instance is paused. A `step` or `press` whose caller
goes away SHALL stop advancing time.

#### Scenario: Step in manual mode

- **GIVEN** an instance in manual mode at sim time 0
- **WHEN** `asil step 8s` runs
- **THEN** the result reports sim time 8000000 µs, and status shows the D3AA in power-down standby (`sleep` 3)

#### Scenario: Step in real time

- **WHEN** `asil step 1s` runs against a `realtime` instance
- **THEN** it fails with `wrong_mode`, exit status 1

#### Scenario: Caller goes away

- **WHEN** the caller of `asil step 24h` is interrupted
- **THEN** sim time stops soon after, and the instance takes the next command

### Requirement: Set inputs

`asil set CH=V ...` SHALL set one or more input channels, `button` (0 or 1),
`vbat` (volts, 0 to 10) and `temp` (degrees Celsius, -40 to 150), all at
the same sim time and in the order given. While a plant runs, `vbat` and
`temp` SHALL fail with `wrong_mode`. An unknown channel SHALL fail
with `unknown_channel` and an out-of-range or non-numeric value with
`value_out_of_range`; on any failure no value SHALL be applied. The result
SHALL report the sim time at which the values took effect.

#### Scenario: Set battery and temperature

- **GIVEN** an instance started with `--plant none`
- **WHEN** `asil set vbat=3.2 temp=45` runs
- **THEN** both values take effect at the same sim time, and status reports them in `inputs`

#### Scenario: One bad value

- **GIVEN** an instance started with `--plant none`
- **WHEN** `asil set vbat=3.2 temp=hot` runs
- **THEN** it fails with `value_out_of_range`, and `inputs.vbat` is unchanged

#### Scenario: Plant owns the battery voltage

- **GIVEN** a D3AA instance with the plant
- **WHEN** `asil set vbat=3.0` runs
- **THEN** it fails with `wrong_mode`, exit status 1, and the inputs are unchanged

### Requirement: Inputs take effect at a known sim time

In `manual` mode an input SHALL take effect at the current sim time. In
`realtime` mode it SHALL take effect at the sim time the instance has
reached when the supervisor receives the command, never earlier than an
input accepted before it. Every input change SHALL appear in the watch
stream with that sim time.

#### Scenario: Manual determinism

- **GIVEN** two manual instances of the same build, each started with an erased EEPROM, `vbat` 3.7 and `temp` 25
- **WHEN** both run the same sequence of `step`, `set` and `press` commands
- **THEN** their watch streams have the same input and output events with the same sim times

#### Scenario: Equivalent to the scenario driver

- **GIVEN** a manual D3AA instance started with an erased EEPROM
- **WHEN** it runs `step 8s`, `set button=1`, `step 100ms`, `set button=0`, `step 1900ms`, `set button=1`, `step 100ms`, `set button=0`, `step 9900ms`
- **THEN** its input and output events match the trace of `e2e/testdata/d3aa-click.json` line for line up to 20000 ms

### Requirement: Press with click notation

`asil press SEQ` SHALL accept `NC` (N clicks) and `NH` (N−1 clicks, then a
press held), with N from 1 to 20. A click is a press of `--press` (default
60 ms), clicks are separated by `--gap` (default 120 ms), and a hold lasts
`--hold` (default 500 ms). The button edges SHALL be applied at exact sim
times from the sim time at which the press starts. Any other SEQ SHALL fail
with `invalid_argument`.

#### Scenario: Three clicks

- **GIVEN** a manual instance at sim time T
- **WHEN** `asil press 3C` runs
- **THEN** the watch stream shows `button` 1 at T, 0 at T+60 ms, 1 at T+180 ms, 0 at T+240 ms, 1 at T+360 ms and 0 at T+420 ms

#### Scenario: Hold

- **WHEN** `asil press 1H --hold 2000` runs
- **THEN** the button goes to 1 and back to 0 2000 ms of sim time later

#### Scenario: Bad sequence

- **WHEN** `asil press 3X` runs
- **THEN** it fails with `invalid_argument` and no input changes

### Requirement: Press timing and completion

`press` SHALL return after its last release has taken effect, and report
the sim times of its first press and last release. In `manual` mode, it
SHALL advance sim time to the last release. In `realtime` mode, it SHALL
take as long as the sequence lasts at the instance's speed. While a press is
in progress or `button` was set to 1, a new `press` SHALL fail with
`button_busy`.

#### Scenario: Manual press moves time

- **GIVEN** a manual instance at sim time 8000 ms
- **WHEN** `asil press 1C` runs
- **THEN** the result reports the press at 8000 ms and the release at 8060 ms, and status reports sim time 8060 ms

#### Scenario: Overlapping press

- **GIVEN** a realtime instance with `press 1H --hold 5000` in progress
- **WHEN** a second `asil press 1C` runs
- **THEN** it fails with `button_busy` and the first press completes unchanged

### Requirement: Halted instances refuse inputs and time

When the instance is in phase `halted` or `stopping`, `set`, `press` and
`step` SHALL fail with `halted` or `stopping` and change nothing.

#### Scenario: Set after halt

- **GIVEN** a halted instance
- **WHEN** `asil set vbat=3.0` runs
- **THEN** it fails with `halted`, exit status 1

### Requirement: Ambient temperature

While a plant runs, `asil set ambient=V` SHALL set the plant's ambient
temperature (degrees Celsius, -40 to 60) at the same sim time as the
other values of the command. Without a plant, `ambient` SHALL fail with
`wrong_mode`.

#### Scenario: Warmer ambient

- **GIVEN** a manual D3AA instance with the plant at 25 C ambient, cooled down
- **WHEN** `asil set ambient=40` runs and sim time is stepped by 30 min
- **THEN** status reports ambient 40, and `plant.t_driver` is within 1 C of 40

#### Scenario: Ambient without a plant

- **GIVEN** an instance started with `--plant none`
- **WHEN** `asil set ambient=30` runs
- **THEN** it fails with `wrong_mode`, exit status 1
