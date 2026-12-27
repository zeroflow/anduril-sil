# Spec Delta

## MODIFIED Requirements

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
