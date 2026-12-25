# backend-comparison Specification

## Purpose

Shows how far the fast host build of a target is from its real AVR image in
the emulator, and fails when the distance grows beyond fixed limits.

## Requirements

### Requirement: Compare the two backends of a target

`asil compare` SHALL run every scenario of the target's manifest on the host
build and on the AVR image of the same fork commit, and compare the two
traces. It SHALL fail if any scenario differs beyond the tolerances and is
not a listed difference.

#### Scenario: X4 on the lock commit

- **WHEN** `asil compare --target fireflies/lume-x1/attiny1616 --out cmp-out` runs on the lock commit
- **THEN** the exit status is 0, and stdout holds the number of scenarios compared and the largest time difference found

#### Scenario: Behaviour differs

- **GIVEN** a firmware patch that overflows 16 bits in the stepped ramp
- **WHEN** both backends of the X4 run the stepped ramp with it
- **THEN** the comparison fails and names the scenario, the channel, and the first differing value with its time on both sides

#### Scenario: Target with one backend

- **WHEN** `asil compare` runs for `hank/emisar-d3aa`
- **THEN** it fails with `backend_unavailable`, exit status 1, and a message naming the missing backend

### Requirement: What is compared

The comparison SHALL cover every channel of the golden projection for
scenarios without a plant, and `dbg.state` and `dbg.level` for scenarios with
one. Each channel SHALL have the same values in the same order on both
sides. States shorter than a limit SHALL be left out on both sides: 200 us,
unless the target's manifest sets another. The X4's manifest SHALL set 250 us.

#### Scenario: Two register writes

- **GIVEN** an aux state between two register writes that lasts 215 us on the X4's AVR image and no time on the host
- **WHEN** the traces are compared
- **THEN** this is no difference

#### Scenario: Channel order

- **GIVEN** two channels that change 20 us apart on the AVR side and at one sim time on the host
- **WHEN** the traces are compared
- **THEN** this is no difference

#### Scenario: Missing blink

- **WHEN** one side has a level change that the other does not have
- **THEN** the comparison fails and names `dbg.level` and the time of that change

### Requirement: Fixed time tolerance

The two times of a change SHALL differ by at most 20 ms plus 5 % of the time
the CPU was awake since the last button change. The two numbers SHALL be the
same for every scenario and SHALL be written in the manifest. A change that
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

### Requirement: Tolerance after a button change

For a time that the manifest gives (X4: 1000 ms) after a button change, the
tolerance that applied right before that change SHALL still hold where it is
larger. Further button changes SHALL NOT pass it on.

#### Scenario: Press during a readout

- **GIVEN** a readout that has run for 7.6 s, so 400 ms are allowed, and one side is 180 ms ahead
- **WHEN** a click ends it, and the last blink ends 90 ms after the press on one side and 270 ms after it on the other
- **THEN** the comparison passes; 1.1 s after the press the same distance would fail

### Requirement: Listed differences

The manifest MAY list a difference with scenario, channel, start time and
reason. A listed difference SHALL be reported as known and SHALL NOT fail the
comparison. An entry SHALL NOT cover a difference of the channel that comes
before its start time. A listed difference that does not occur SHALL be reported as
stale and SHALL fail it.

#### Scenario: End of the battery readout

- **GIVEN** the X4's entries for `battcheck-3c` from 16.3 s on
- **WHEN** the host build begins one more blink at 16.35 s
- **THEN** the scenario is reported as known, and the comparison passes

#### Scenario: Difference before the entry's start

- **GIVEN** the same entries
- **WHEN** the readout before the press at 16 s is too fast on the host build
- **THEN** the comparison fails and names `battcheck-3c`

#### Scenario: Stale entry

- **GIVEN** an entry for a scenario whose traces agree
- **WHEN** the comparison runs
- **THEN** it fails and names the entry

### Requirement: Comparison report

The output directory SHALL hold a machine-readable result, a Markdown summary
and both traces of every scenario. For each scenario the result SHALL give
the largest time difference, its channel and time, and the share of the
tolerance it used.

#### Scenario: Drift becomes visible

- **WHEN** a firmware change moves the battery readout from 40 % to 80 % of its tolerance
- **THEN** the comparison passes and the summary shows 80 % for that scenario
