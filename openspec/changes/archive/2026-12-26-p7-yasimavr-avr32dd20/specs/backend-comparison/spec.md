# Spec Delta

## MODIFIED Requirements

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

- **WHEN** `asil compare` runs for `hank/emisar-d4k-3ch`
- **THEN** it fails with `backend_unavailable`, exit status 1, and a message naming the missing backend

#### Scenario: D3AA on the lock commit

- **WHEN** `asil compare --target hank/emisar-d3aa --out cmp-out` runs on the lock commit
- **THEN** the exit status is 0, with the same time tolerances as for the X4 and no listed difference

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
