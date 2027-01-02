# asil-instance Specification

## Purpose

The lifecycle of a named simulated light: starting it from a pinned firmware
build, finding and stopping it, reporting its state, keeping its EEPROM, and
handling the firmware's resets and ends while the instance runs.

## Requirements

### Requirement: Instance names

An instance name SHALL match `^[a-z0-9]([a-z0-9-]*[a-z0-9])?$` and be at
most 32 characters. Any other name SHALL be rejected with `invalid_name`
before anything is created on disk, with a message that says which rule
it broke.

#### Scenario: Bad name

- **WHEN** `asil up Bad_Name` runs
- **THEN** it fails with `invalid_name`, exit status 1, and no state or runtime directory for that name exists afterwards

### Requirement: Start an instance

`asil up NAME` SHALL build the firmware for `--target` (default
`hank/emisar-d3aa`) and `--backend` from the fork commit pinned in `anduril.lock`, or use
`--fw BINARY`. It then starts a supervisor process that outlives the
command and returns once the firmware has completed the sim-bus handshake.
The result SHALL name the instance, the supervisor PID, the target, the
fork commit, the backend, the time mode and the speed.

#### Scenario: Up and ready

- **WHEN** `asil up a` runs
- **THEN** it exits 0 after the handshake, and `asil status a` right after reports phase `ready`, target `hank/emisar-d3aa` and the commit from `anduril.lock`

#### Scenario: Supervisor fails to start

- **WHEN** the firmware exits before the handshake completes
- **THEN** `asil up` fails with exit status 2, `error.code` `serve_failed`, and the end of the supervisor log in `error.detail`, and no live instance is left behind

### Requirement: Boot inputs

Without a plant, `asil up` SHALL take `--vbat` (default 3.7 V) and
`--temp` (default 25 C), with the ranges of `asil set`, as the inputs the
firmware boots with; `button` SHALL start at 0. Values out of range SHALL
fail with `value_out_of_range` before anything starts. With a plant,
`--vbat` and `--temp` SHALL fail with `invalid_argument`.

#### Scenario: Low battery at boot

- **WHEN** `asil up a --plant none --vbat 3.0` runs
- **THEN** status reports `inputs.vbat` 3.0 from the first boot on, and the boot `in` events carry 3.0

#### Scenario: Fixed inputs with the plant

- **WHEN** `asil up a --vbat 3.0` runs on the D3AA without `--plant none`
- **THEN** it fails with `invalid_argument`, exit status 1, and no instance starts

### Requirement: One supervisor per instance

Starting an instance that is already live SHALL fail with
`already_running`. Two concurrent `up` or `down` commands for the same
name SHALL not both proceed: the second SHALL fail with `instance_busy`.
Instances with different names SHALL be independent.

#### Scenario: Already running

- **GIVEN** live instance `a`
- **WHEN** `asil up a` runs again
- **THEN** it fails with `already_running` and the live instance is unaffected

#### Scenario: Two instances

- **WHEN** `asil up a` and `asil up b` both run
- **THEN** both are live, and an input set on `a` does not show up in `b`'s status

### Requirement: Stop an instance

`asil down NAME` SHALL end the firmware with `bye`, stop the supervisor
and remove the instance's runtime files. If the supervisor does not stop
in time, it SHALL be terminated and then killed. Stopping an instance that
is not live SHALL succeed and report `stopped: false`. No firmware process
SHALL be left running after `down` or after the supervisor dies.

#### Scenario: Down

- **GIVEN** live instance `a`
- **WHEN** `asil down a` runs
- **THEN** it reports `stopped: true`, `asil list` no longer shows `a`, and no firmware process of `a` remains

#### Scenario: Supervisor killed

- **WHEN** the supervisor of `a` is killed with SIGKILL
- **THEN** its firmware process exits as well, and `asil status a` fails with `not_running`

### Requirement: Status

`asil status [NAME]` SHALL report the instance's phase (`starting`,
`ready`, `halted`, `stopping`), target, fork commit, time mode, speed,
current sim time in µs, current input values, the latest value of every
output channel, the number of firmware boots, and the last firmware end
(reason, sim time, status) if there was one. A supervisor that answers
SHALL make the command exit 0 whatever the phase.

#### Scenario: Status after a click

- **GIVEN** a manual D3AA instance stepped to 8000 ms, pressed with `1C` and stepped 1 s further
- **WHEN** `asil status` runs
- **THEN** `outputs` holds a nonzero `reg.dac0_data` and `inputs.button` is 0

### Requirement: List

`asil list` SHALL report every live instance of the user with its name,
supervisor PID, phase, target, mode and sim time. Instances whose
supervisor is gone SHALL not be listed.

#### Scenario: List two

- **GIVEN** live instances `a` and `b`
- **WHEN** `asil list` runs
- **THEN** the result lists exactly `a` and `b`

### Requirement: Private per-user state

Instance state and runtime files SHALL live in per-user directories with
mode 0700 that the user owns. A directory that is a symlink, is owned by
another user or is readable by others SHALL be refused with
`unsafe_runtime_dir`. The control socket SHALL have mode 0600.

#### Scenario: Unsafe runtime directory

- **WHEN** the runtime base directory has mode 0755
- **THEN** `asil up a` fails with `unsafe_runtime_dir` and exit status 2

### Requirement: EEPROM persists per instance

Each instance SHALL have an EEPROM file that the firmware reads and writes. It
SHALL survive `down` and `up`, and it SHALL be bound to its target.
`up --fresh-eeprom` SHALL erase it, and no other target's. `up` with another
target SHALL fail with `target_mismatch` unless `--fresh-eeprom` or `--web` is
given. With `--web` each target SHALL have an EEPROM of its own.

#### Scenario: Setting survives down and up

- **GIVEN** instance `a` where the D3AA ramp style was toggled
- **WHEN** `asil down a` and `asil up a` run
- **THEN** the firmware boots with the toggled ramp style

#### Scenario: Target change

- **GIVEN** instance `a` was last started with target `hank/emisar-d3aa`
- **WHEN** `asil up a --target fake` runs without `--fresh-eeprom`
- **THEN** it fails with `target_mismatch` and exit status 1

#### Scenario: Fresh EEPROM of another light

- **GIVEN** instance `a` with a changed setting of light X
- **WHEN** `asil up a --target Y --web --fresh-eeprom` runs, and later `asil up a --target X --web`
- **THEN** Y starts with an erased EEPROM, and X still has its setting

### Requirement: Firmware reset and end

When the firmware ends its run with reason `reset`, the supervisor SHALL
start it again with the same EEPROM file, as the MCU would reboot. Sim time
SHALL continue from the reset, and the boot count SHALL increase. Any other
end SHALL put the instance in phase `halted`: status and watch still
answer, inputs and time commands fail with `halted`, and `down` stops it.

#### Scenario: Reset reboots

- **WHEN** the firmware ends with reason `reset` at sim time T
- **THEN** a new firmware process completes the handshake, `boots` is 2, and later events carry sim times after T

#### Scenario: No progress halts

- **WHEN** the firmware ends with reason `no_progress`
- **THEN** status reports phase `halted` with the end reason, and `asil step 1s` fails with `halted`, exit status 1

### Requirement: Plant mode at up

`asil up` SHALL take `--plant` with `auto` (the default: on when the
target has a light model), `on` or `none`. The plant mode SHALL be fixed
for the life of the instance and reported by `up` and `status`.

#### Scenario: Default on the D3AA

- **WHEN** `asil up a` runs with target `hank/emisar-d3aa`
- **THEN** the result and status report the plant as on

#### Scenario: Default without a light model

- **WHEN** `asil up a --target fake` runs
- **THEN** the instance starts without a plant, and status reports `plant` as `null`

### Requirement: Plant boot inputs

With a plant, `asil up` SHALL take `--battery` (default from the light
model), `--soc` (0 to 1, default 1) and `--ambient` (-40 to 60 C, default
25). The firmware SHALL boot with the battery's no-load voltage at that
state of charge and with the ambient temperature, both nodes starting at
ambient. Values out of range SHALL fail with `value_out_of_range`, and
these flags with `--plant none` with `invalid_argument`.

#### Scenario: Plant at boot

- **WHEN** `asil up a --battery li-ion-14500 --soc 0.5 --ambient 30` runs on the D3AA
- **THEN** the boot `in` events carry the cell's open-circuit voltage at state of charge 0.5, rounded to 1 mV, and `temp` 30

#### Scenario: State of charge out of range

- **WHEN** `asil up a --soc 1.5` runs on the D3AA
- **THEN** it fails with `value_out_of_range`, exit status 1

### Requirement: Plant state in status

`asil status` SHALL report `plant`: `null` without a plant, otherwise the
light model id, battery id, ambient temperature and the current value of
each `plant.*` channel.

#### Scenario: Plant in status

- **GIVEN** a manual D3AA instance with the plant and battery `nimh-aa`, clicked on and stepped 10 s
- **WHEN** `asil status` runs
- **THEN** `plant.battery` is `nimh-aa`, `plant.i_led` is greater than 0, and `plant.soc` is below 1

### Requirement: EEPROM is shared between backends

An instance's EEPROM SHALL belong to its target, not to its backend.

#### Scenario: Change the backend

- **GIVEN** an X4 instance on the host build that left the Simple UI and was stopped
- **WHEN** it starts again with `--backend avr`
- **THEN** it starts in the Advanced UI

### Requirement: LED at start

With a plant, `asil up` SHALL take `--led` and a scenario's `plant` object MAY hold `led`; the default is the light's own LED.
An LED that does not fit SHALL fail before the firmware starts. `--led` with `--plant none` SHALL fail with `invalid_argument`.

#### Scenario: Another LED

- **WHEN** `asil up a --target hank/emisar-d4v2 --led ID` runs with an LED that fits
- **THEN** the instance runs with it, and `asil status` names it

#### Scenario: Scenario with an LED

- **WHEN** a scenario with `plant.led` runs twice through `asil run`
- **THEN** both traces are byte-identical and differ from the trace with the own LED

### Requirement: LED in the state

The state SHALL list the LEDs of the light with type, number and channels, whether the present current per LED is within the
datasheet's range, within the tested range or beyond it, and whether it is above the rated current. Without a rated current it
SHALL say that none is known. `asil status` and the answer of `asil light` SHALL give the tier of the light with its LED. These values SHALL NOT be part of the trace.

#### Scenario: Above the rated current

- **WHEN** the Emisar D4v2 (FET+1) with the 519A is in turbo on a full cell
- **THEN** the state says that the current is above the rated one and within the tested range

### Requirement: Another LED in the running instance

`asil light --led ID` SHALL go on with the same light and another LED. The firmware SHALL start anew and the light cold; EEPROM, cell, charge,
ambient temperature, sensor error, speed and pause SHALL stay. When it does not start, the former LED SHALL come back.
A change to another light without `--led` SHALL give that light's own LED.

#### Scenario: Change of the LED

- **GIVEN** a running light at speed 5 with a half empty cell
- **WHEN** `asil light --led ID` runs
- **THEN** the light runs with that LED, at speed 5 and with the same charge

#### Scenario: LED that does not fit

- **WHEN** the LED does not fit the light
- **THEN** the command fails with `led_incompatible` and the light goes on undisturbed
