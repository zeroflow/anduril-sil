# Spec Delta

## ADDED Requirements

### Requirement: Names start with who makes or sells it

An LED model SHALL name its maker, and a light model with a name SHALL name its brand, each in a field of its own. Every text that
people read SHALL put it in front: "Nichia 519A", "Emisar D1 (linear)". An LED sold under a shop's own brand SHALL be marked as
a house brand, whose real maker and datasheet are not known. Ids, file names and targets SHALL NOT follow these names.

#### Scenario: House brand

- **WHEN** the sources of the FFL351A are shown
- **THEN** it is called "FireFlies FFL351A", and the page says that its maker and a datasheet are not known

#### Scenario: Missing maker

- **WHEN** an LED model has no maker
- **THEN** loading fails and names the field

### Requirement: LED models name their sources and range

An LED model SHALL name its type, its voltage class (3, 6 or 12 V), its sources, whether its light is that of the bare LED
or that in front of a light, and the highest current that was tested. With a datasheet it SHALL also name the rated current and
the current up to which the datasheet was used. A part that comes from a third-party test SHALL be marked as such with its
source, and with whether the test destroyed the LED.

#### Scenario: Datasheet and test

- **WHEN** the model of the 519A is read
- **THEN** it names the Nichia document up to its highest current, and the test with its URL above that

#### Scenario: No datasheet

- **WHEN** the model of the FFL351A is read
- **THEN** it names no datasheet and no rated current, and the whole table is marked as a test

#### Scenario: Missing source

- **WHEN** an LED model has a current range without a source
- **THEN** loading fails and names the range

### Requirement: LED tables follow from their raw points

For every LED model built from a datasheet, the repo SHALL hold the points as read and the command that computes the table from them.

#### Scenario: Table changed by hand

- **WHEN** a value in such a table is changed without its raw points
- **THEN** a unit test fails and names the LED

### Requirement: LEDs that fit a light

A light SHALL take an LED when the LED's voltage class is that of the positions on its board. A model
fitted to one light SHALL fit that light only. Every other LED SHALL be refused with `led_incompatible`, and the message
SHALL name the reason.

#### Scenario: 6 V LED on a linear driver

- **WHEN** the XHP70.3 HI (6 V) is chosen for the Emisar D1 (linear)
- **THEN** it fails with `led_incompatible`, the message names both voltages, and no firmware starts

#### Scenario: LED that no light takes yet

- **WHEN** the models are checked
- **THEN** the XHP70.3 HI is valid and has its sources, and each of the seven lights refuses it

#### Scenario: Unknown LED

- **WHEN** an LED is chosen that does not exist
- **THEN** it fails with `unknown_model` and names the LEDs that fit the light

### Requirement: Tier of a light with an LED

A light model SHALL say whether it was `measured` with its own LED, is `derived` from another light with the same type of driver, or is
`estimated`. `measured` SHALL name its report. With another LED a measured light SHALL be derived; the other tiers SHALL stay.

#### Scenario: Measured light with another LED

- **WHEN** the Emisar D1 (linear) gets the SST-20
- **THEN** it is derived, and with its own SFT-40 it is measured

#### Scenario: Light that was never measured

- **WHEN** the Emisar D4K gets any LED that fits
- **THEN** it is derived, and the sentence says that this light was never measured

#### Scenario: Measured without a report

- **WHEN** a light file says `measured` and names no report in `docs/hardware-checks`
- **THEN** loading fails and names the field
