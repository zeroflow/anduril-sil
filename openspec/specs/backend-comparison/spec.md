# backend-comparison Specification

## Purpose

Shows how far the fast host build of a target is from its real AVR image in
the emulator, and fails when the distance grows beyond fixed limits.

## Requirements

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

#### Scenario: D4S on the lock commit

- **WHEN** `asil compare --target hank/emisar-d4s --out cmp-out` runs on the lock commit
- **THEN** it compares simavr with yasimavr by the limits of the D4K, the exit status is 0, and no difference is listed

### Requirement: What is compared

The comparison SHALL cover every channel of the golden projection for
scenarios without a plant, and `dbg.state` and `dbg.level` for scenarios with
one. Each channel SHALL have the same values in the same order on both
sides. States shorter than a limit SHALL be left out on both sides: 200 us,
unless the target's manifest sets another. The X4's manifest SHALL set 250 us, the
D3AA's 600 us.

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

#### Scenario: First level of the boot load test

- **GIVEN** a level at boot that lasts 538 us on the D3AA's host build and 482 us on its AVR image, because it begins at any moment of the ADC's rhythm
- **WHEN** the traces are compared
- **THEN** this is no difference, and the levels after it, 683 us each, are compared

#### Scenario: State pushed and dropped

- **GIVEN** a UI state that is entered and left again within 484 us on the D3AA's AVR image and at one sim time on the host
- **WHEN** the traces are compared
- **THEN** this is no difference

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

### Requirement: Limits in thermal regulation

The manifest MAY give thermal limits for a plant scenario, with a start time
and a reason. They SHALL hold only for `dbg.level`, from the first thermal
step-down after the start time to the next button change. There the values and
their order SHALL be the same on both sides, the first step-down SHALL be at
most the given time apart (X4: 2.5 s), and the two levels at most the given
number apart at any time (X4: 3). All other changes SHALL keep the usual limits.

#### Scenario: One temperature check earlier

- **GIVEN** the X4's thermal limits for `plant-thermal`
- **WHEN** the AVR image makes its first step-down 1.0 s earlier than the host build and later ones up to 3.6 s apart, with the levels never more than 3 apart
- **THEN** the comparison passes, and the summary shows these distances

#### Scenario: Regulation starts too early

- **WHEN** the first step-down is more than 2.5 s apart
- **THEN** the comparison fails and names `dbg.level` and both times

#### Scenario: Levels run apart

- **WHEN** the levels are 4 apart at some time in the thermal regulation
- **THEN** the comparison fails and names that time and both levels

#### Scenario: No step-down

- **WHEN** one side has no step-down before the next button change
- **THEN** the comparison fails

#### Scenario: Faults outside the regulation

- **WHEN** the stepped ramp overflows 16 bits, or the host build does not charge the interrupt time
- **THEN** the comparison fails as without the thermal limits

### Requirement: Tolerance between two emulators

Between two emulators, which run the same instructions, the two times of a
change SHALL differ by at most 5 ms plus 1 % of the time the CPU was awake since
the last button change. The median of all time differences of a scenario SHALL be at
most 100 us. The other rules of the time tolerance SHALL stay the same.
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

#### Scenario: Small error in many places

- **GIVEN** yasimavr without its timer queue patch, or simavr without its patch for pending interrupts, with every single change inside its own limit
- **WHEN** the D4K is compared
- **THEN** the comparison fails and names the scenario, its median time difference and the limit

#### Scenario: Two correct emulators

- **WHEN** the D4K and the D4S are compared with all patches
- **THEN** every scenario passes, and the report names its median time difference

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

### Requirement: The D4v2 is compared between the emulators

`asil compare` SHALL compare yasimavr with simavr for `hank/emisar-d4v2`, with a
tolerance no wider than the D4K's.

#### Scenario: D4v2 on the lock commit

- **WHEN** `asil compare --target hank/emisar-d4v2 --out cmp-out` runs on the lock commit
- **THEN** the exit status is 0, and no difference is listed

#### Scenario: Variable period missing

- **WHEN** the D4v2 is compared with simavr's patch for the variable period of timer 1 removed
- **THEN** the comparison fails

### Requirement: The 0273 is compared between the emulators

`asil compare` SHALL compare yasimavr with simavr for `hank/noctigon-dm11/boost`, with a tolerance no wider than
the D4v2's.

#### Scenario: 0273 on the lock commit

- **WHEN** `asil compare --target hank/noctigon-dm11/boost --out cmp-out` runs on the lock commit
- **THEN** the exit status is 0, and no difference is listed

### Requirement: The D1 is compared between the emulators

`asil compare` SHALL compare yasimavr with simavr for `hank/emisar-d1v2/nofet`, with a tolerance no
wider than the 0273's.

#### Scenario: D1 on the lock commit

- **WHEN** `asil compare --target hank/emisar-d1v2/nofet --out cmp-out` runs on the lock commit
- **THEN** the exit status is 0, and no difference is listed
