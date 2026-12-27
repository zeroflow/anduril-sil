# Spec Delta

## ADDED Requirements

### Requirement: Tolerance between two emulators

Between two emulators, which run the same instructions, the two times of a
change SHALL differ by at most 5 ms plus 1 % of the time the CPU was awake since
the last button change. The other rules of the time tolerance SHALL stay the same.
An error of one emulator that is known to pass these limits SHALL be listed in
the README with the test program that finds it.

#### Scenario: Standby tick wrong in one emulator

- **WHEN** the D4K is compared with simavr's watchdog patch removed
- **THEN** the comparison fails and names a scenario with sleep

#### Scenario: Error below the limits

- **GIVEN** simavr without its patch for a write of 0 to TCNT0, which the comparison does not notice
- **WHEN** the test programs run
- **THEN** the TCNT0 program fails for simavr and names both times

#### Scenario: Slow drift

- **GIVEN** a change 6 s after the last click, with the CPU awake all the time
- **WHEN** it comes 80 ms later in one emulator
- **THEN** the comparison fails, because 65 ms are allowed there

### Requirement: Cause of a difference between emulators

A difference between two emulators SHALL be settled by a source outside both:
the datasheet, the instruction set manual, or a cycle count from the
disassembly. The wrong emulator SHALL be corrected by a patch with a test program. A
listed difference between two emulators SHALL name its cause and source. Where no
source settles it, the entry SHALL say that only a real chip can.

#### Scenario: Entry without a source

- **WHEN** the manifest lists a difference between two emulators without a source
- **THEN** the comparison fails with `invalid_argument` naming the entry

#### Scenario: Error found by the comparison

- **WHEN** a difference turns out to be an error of one emulator
- **THEN** a shared test program shows it, fails without the patch and passes with it

### Requirement: Battery check race on both emulators

The outcome of 3C from off in the Simple UI SHALL be measured on both
emulators for the same click timings and start times. The result SHALL be
reported per timing, with the state of the fade-out when battery check begins.

#### Scenario: Same outcome

- **WHEN** 3C runs with 60 ms presses every 120 ms and with 50 ms presses every 100 ms, each from several start times within a tick
- **THEN** the report gives for each timing how many runs abort in each emulator, and names every timing where they disagree

#### Scenario: Proposed correction

- **GIVEN** a firmware patch that leaves the loop when a delay was interrupted
- **WHEN** the same timings run with it
- **THEN** every run shows the battery readout in both emulators

## MODIFIED Requirements

### Requirement: Compare the two backends of a target

`asil compare` SHALL run every scenario of the target's manifest on two
backends of the same fork commit, and compare the two traces. The two SHALL be the
host build and the AVR image where the target has both, else its two emulators,
unless the command names others. It SHALL fail if any scenario differs beyond the tolerances and is
not a listed difference.

#### Scenario: X4 on the lock commit

- **WHEN** `asil compare --target fireflies/lume-x1/attiny1616 --out cmp-out` runs on the lock commit
- **THEN** the exit status is 0, and stdout holds the number of scenarios compared and the largest time difference found

#### Scenario: Behaviour differs

- **GIVEN** a firmware patch that overflows 16 bits in the stepped ramp
- **WHEN** both backends of the X4 run the stepped ramp with it
- **THEN** the comparison fails and names the scenario, the channel, and the first differing value with its time on both sides

#### Scenario: Target with one backend

- **WHEN** `asil compare` runs for `hank/emisar-d4k-3ch` with the backends `host` and `yasimavr`
- **THEN** it fails with `backend_unavailable`, exit status 1, and a message naming `host`

#### Scenario: D3AA on the lock commit

- **WHEN** `asil compare --target hank/emisar-d3aa --out cmp-out` runs on the lock commit
- **THEN** the exit status is 0, with the same time tolerances as for the X4 and no listed difference

#### Scenario: D4K on the lock commit

- **WHEN** `asil compare --target hank/emisar-d4k-3ch --out cmp-out` runs on the lock commit
- **THEN** it compares simavr with yasimavr, the exit status is 0, and stdout names both backends

### Requirement: Fixed time tolerance

Between a host build and an AVR image, the two times of a change SHALL differ by at most 20 ms plus 5 % of the time
the CPU was awake since the last button change. The two numbers SHALL be the
same for every scenario and SHALL be written in the manifest. Only the thermal
limits of a scenario replace them, for the changes they cover. A change that
lies within its tolerance of the scenario's end MAY be missing on one side.

#### Scenario: Slow battery readout

- **GIVEN** a blink 6 s after the last click, with the CPU awake all the time
- **WHEN** it comes 250 ms later on one side
- **THEN** the comparison passes, because 320 ms are allowed there

#### Scenario: Colour change in sleep

- **GIVEN** a light that has slept for 60 s since the last click
- **WHEN** an aux colour change comes 100 ms later on one side
- **THEN** the comparison fails, because sleep adds no tolerance

#### Scenario: Interrupt time missing on the host

- **WHEN** the fork commit before the ADC interrupt correction is compared
- **THEN** the battery check scenario fails

### Requirement: Comparison report

The output directory SHALL hold a machine-readable result, a Markdown summary
and both traces of every scenario. Every one of them SHALL name each side by its
backend. For each scenario the result SHALL give
the largest time difference, its channel and time, and the share of the
tolerance it used.

#### Scenario: Drift becomes visible

- **WHEN** a firmware change moves the battery readout from 40 % to 80 % of its tolerance
- **THEN** the comparison passes and the summary shows 80 % for that scenario

#### Scenario: Two emulators

- **WHEN** the D4K is compared
- **THEN** the result and the summary name the sides `simavr` and `yasimavr`, and the summary contains neither side as `host`
