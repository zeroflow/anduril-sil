# plant-library Specification

## Purpose

The plant's model data as files in the repo: light, LED and battery models
that are chosen by id, checked when they are loaded, and extended by adding
a file, so that a new cell or light needs data and no code.

## Requirements

### Requirement: Models are data files

Light, LED and battery models SHALL be TOML files under `plant/lights/`,
`plant/leds/` and `plant/batteries/`. A model's id SHALL be its file name
without `.toml`. Every numeric parameter SHALL carry its unit in its key
or in the file's documented schema, and each file SHALL name the source
of its values.

#### Scenario: Battery found by id

- **GIVEN** the file `plant/batteries/nimh-aa.toml`
- **WHEN** `asil up a --battery nimh-aa` runs on the D3AA
- **THEN** the instance runs with that model, and status reports battery `nimh-aa`

### Requirement: A cell model is added without code

Adding one battery file with an open-circuit voltage curve, internal
resistance, RC pair, capacity and form factor SHALL make that cell usable
with every light whose model accepts its form factor, without a code
change or a rebuild of `asil`.

#### Scenario: New cell file

- **GIVEN** a new file `plant/batteries/test-cell.toml` with form factor `14500` and valid values
- **WHEN** `asil up a --battery test-cell` runs on the D3AA
- **THEN** the instance starts with that cell

### Requirement: Shipped battery models

The library SHALL contain `li-ion-14500` (generic Li-ion 14500),
`nimh-aa` (low self-discharge NiMH AA), `alkaline-aa`, `samsung-50s`
(21700) and `sony-vtc6` (18650), with values from datasheets or
published tests.

#### Scenario: All shipped models load

- **WHEN** every file under `plant/batteries/` is loaded
- **THEN** each passes validation, and the five ids above are present

### Requirement: Light model per target

A target SHALL run with the plant only if a light model names it. The
light model SHALL hold the driver parameters, the LED model id with the
number of LEDs in series, the thermal parameters, the accepted battery form factors and the default
battery id. A light model with a boost converter SHALL also hold the boost
efficiency and input current limit. A light model with a linear driver
SHALL NOT need them.

#### Scenario: D3AA has a light model

- **WHEN** `asil up a` runs with target `hank/emisar-d3aa` and no plant flags
- **THEN** the instance runs with the plant and the light model's default battery

#### Scenario: Parameters of the wrong driver kind

- **WHEN** a linear light model carries boost parameters, or a boost light model lacks them
- **THEN** loading fails with `invalid_model`, naming the file and the key

#### Scenario: Target without a light model

- **WHEN** `asil up a --target fake --plant on` runs
- **THEN** it fails with `no_light_model`, exit status 1

### Requirement: Battery form factor is checked

Choosing a battery whose form factor the light model does not accept SHALL
fail with `battery_incompatible`, naming the battery's form factor and the
accepted ones, before anything starts.

#### Scenario: 21700 cell in the D3AA

- **WHEN** `asil up a --battery samsung-50s` runs on the D3AA
- **THEN** it fails with `battery_incompatible`, exit status 1, and `error.detail` names `21700` and the D3AA's accepted form factors

### Requirement: Unknown model ids

A battery or LED id that has no file SHALL fail with `unknown_model`,
listing the known ids of that kind in `error.detail.candidates`.

#### Scenario: Misspelled battery

- **WHEN** `asil up a --battery nimh` runs
- **THEN** it fails with `unknown_model`, exit status 1, and `error.detail.candidates` contains `nimh-aa`

### Requirement: Model files are validated

A model file that does not parse, lacks a required parameter, or holds an
invalid value SHALL make every command that loads it fail with
`invalid_model`, naming the file and the parameter. Invalid values include
a non-increasing curve axis, a negative resistance, capacity or heat
capacity, and an efficiency outside (0, 1].

#### Scenario: Broken battery curve

- **GIVEN** a battery file whose state-of-charge points are not increasing
- **WHEN** `asil up a --battery` with that id runs
- **THEN** it fails with `invalid_model`, exit status 1, and `error.detail` names the file and the curve

### Requirement: Light model declares the aux RGB pins

A light model SHALL be able to declare passive aux RGB outputs: for red,
green and blue, the port and pin that the firmware drives. Off is an
output low, low is an input with pull-up, high is an output high. On a chip
with a pull-up register of its own (attiny1634), the declaration SHALL name
it, and an input without pull-up SHALL count as off. The
suite SHALL read the shown aux colour through this declaration.

#### Scenario: D3AA aux

- **WHEN** the D3AA light model is loaded
- **THEN** it declares red PA3, green PA2 and blue PA0, and the suite decodes a lockout blink frame at 3.75 V as cyan

#### Scenario: Invalid pin

- **WHEN** an aux declaration names a channel that the target does not report, or a pin outside 0 to 7
- **THEN** loading fails with `invalid_model`, naming the file and the key

#### Scenario: Floating input

- **GIVEN** the D4K's pins as inputs with their pull-ups off
- **WHEN** the suite decodes the colour
- **THEN** it is dark

### Requirement: Light model declares an output clamp

A light model SHALL be able to declare an output clamp: a pin and the
level at which it forces the LED output to zero. The power-off invariant
SHALL check this pin. A model without a clamp SHALL skip that invariant.

#### Scenario: D3AA clamp

- **WHEN** the D3AA light model is loaded
- **THEN** it declares the IN- NFET pin PD4, clamping when high

#### Scenario: No clamp declared

- **WHEN** a light model has no clamp
- **THEN** the power-off invariant reports `not_applicable` for its target instead of pass or fail

### Requirement: Parallel LED strings

A light model SHALL be able to give the number of equal LED strings in
parallel, 1 when absent. The driver current SHALL split equally between
the strings.

#### Scenario: Two strings

- **GIVEN** a light model with 2 LEDs in series and 2 strings in parallel
- **WHEN** the driver delivers 2 A
- **THEN** each LED carries 1 A, the output voltage is two forward voltages at 1 A, and the light output is that of four LEDs at 1 A

#### Scenario: Existing model

- **WHEN** the D3AA light model, which gives no parallel count, is loaded
- **THEN** its results are the same as before

#### Scenario: Invalid count

- **WHEN** a light model gives 0 strings in parallel
- **THEN** loading fails with `invalid_model`, naming the file and the key

### Requirement: X4 Stellar light model

The library SHALL contain a light model for `fireflies/lume-x1/attiny1616`
with the default battery `samsung-50s`, accepting 21700 and 18650 cells.
It SHALL declare the aux RGB pins red PC0, green PB0 and blue PB1. It
SHALL mark every value without a source as an estimate.

#### Scenario: Default start

- **WHEN** `asil up a --target fireflies/lume-x1/attiny1616` runs without plant flags
- **THEN** the instance runs with the plant and battery `samsung-50s`

#### Scenario: AA cell refused

- **WHEN** `asil up a --target fireflies/lume-x1/attiny1616 --battery nimh-aa` runs
- **THEN** it fails with `battery_incompatible`

### Requirement: D4K light model

The library SHALL contain a light model for `hank/emisar-d4k-3ch` with
three linear channels (LEDs 1 and 2, LED 3, LED 4), the default battery
`samsung-50s`, accepting 21700 and 18650 cells. It SHALL declare the aux
RGB pins red PA5, green PA4 and blue PA3. It SHALL mark every value without
a source as an estimate.

#### Scenario: Default start

- **WHEN** `asil up a --target hank/emisar-d4k-3ch` runs without plant flags
- **THEN** the instance runs with the plant and battery `samsung-50s`

#### Scenario: Aux colour

- **WHEN** the D4K is in lockout at 3.75 V
- **THEN** the suite decodes a lockout blink frame as cyan

### Requirement: Optional flux loss of an LED model

An LED model SHALL be able to give its flux loss per kelvin of head
temperature above 25 C. A negative value SHALL be invalid.

#### Scenario: Negative loss

- **WHEN** an LED model gives a negative flux loss
- **THEN** loading fails with `invalid_model`, naming the file and the key

### Requirement: Optional body of a light model

A light model SHALL be able to give a body: its heat capacity and its
conductance to the head. One without the other, a value that is not positive,
or a time constant below the plant's stability limit SHALL be invalid.

#### Scenario: Incomplete body

- **WHEN** a light model gives the heat capacity of the body but no conductance
- **THEN** loading fails with `invalid_model`, naming the file and the missing key

### Requirement: D4S light model

The library SHALL contain a light model for `hank/emisar-d4s` with two
channels that feed the same four LEDs: the three 7135 regulators and the FET. It
SHALL mark every value without a source as an estimate, including the battery,
LED and thermal data that stand in for the real parts.

#### Scenario: Default start on the D4S

- **WHEN** `asil up a --target hank/emisar-d4s` runs without plant flags
- **THEN** the instance runs with the plant and the light model's default battery

#### Scenario: Regulated range

- **WHEN** only the 7135 channel runs at full duty on a full cell
- **THEN** the LED current is 1.05 A within 1 %

#### Scenario: Turbo

- **WHEN** the light runs at level 150 on a full cell
- **THEN** the 7135 channel carries no current, and the FET current is what the cell voltage allows, at most the channel's maximum

### Requirement: D4v2 light model

The library SHALL contain a light model for `hank/emisar-d4v2` with two channels that
feed the same four LEDs, the 7135 regulator and the FET, both with a variable period,
and with the light's RGB aux pins. It SHALL mark each value as measured, taken from a
named source, or estimated.

#### Scenario: Default start on the D4v2

- **WHEN** `asil up a --target hank/emisar-d4v2` runs without plant flags
- **THEN** the instance runs with the plant and an 18650 cell

#### Scenario: Regulated range of the D4v2

- **WHEN** only the 7135 channel runs at full duty on a full cell
- **THEN** the LED current is 0.35 A within 1 %, or within 1 % of the measured value once there is one

#### Scenario: Aux colour of the D4v2

- **WHEN** the D4v2 is in lockout at 3.75 V
- **THEN** the aux colour checks read the colour from the pins that the model names

### Requirement: Light model of the 0273

The library SHALL contain a light model for `hank/noctigon-dm11/boost`: a boost converter with four LEDs in
series, whose current follows the PWM level, and the light's RGB aux pins. It SHALL mark
each value as measured, fitted, taken from a named source, or estimated.

#### Scenario: Default start of the 0273

- **WHEN** `asil up a --target hank/noctigon-dm11/boost` runs without plant flags
- **THEN** the instance runs with the plant and an 18650 cell

#### Scenario: Aux colour of the 0273

- **WHEN** the light is in lockout at 3.75 V
- **THEN** the aux colour checks read the colour from the pins that the model names

### Requirement: LED model of the 519A up to 3 A

The library SHALL contain a model of the Nichia 519A from a published measurement up to at
least 3 A, naming the source. The existing 519A model SHALL stay unchanged.

#### Scenario: Lights with the existing model

- **WHEN** the plant scenarios of the D3AA and the D4K run after this change
- **THEN** their traces are byte-identical to those before

### Requirement: Light model of the D1

The library SHALL contain a light model for `hank/emisar-d1v2/nofet`: one linear channel with one LED,
whose duty is relative to the PWM period of the level, and the light's RGB aux pins. It SHALL mark
each value as measured, fitted, taken from a named source, or estimated.

#### Scenario: Default start of the D1

- **WHEN** `asil up a --target hank/emisar-d1v2/nofet` runs without plant flags
- **THEN** the instance runs with the plant and an 18650 cell

### Requirement: LED model of the SFT-40

The library SHALL contain a model of the Luminus SFT-40 with 6500 K from a published measurement up
to at least 9 A, naming the source.

#### Scenario: Other lights and the new LED

- **WHEN** the plant scenarios of all other lights run after this change
- **THEN** their traces are byte-identical to those before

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
