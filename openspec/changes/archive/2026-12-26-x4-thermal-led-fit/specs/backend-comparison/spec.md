# Spec Delta

## MODIFIED Requirements

### Requirement: Fixed time tolerance

The two times of a change SHALL differ by at most 20 ms plus 5 % of the time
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

## ADDED Requirements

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
