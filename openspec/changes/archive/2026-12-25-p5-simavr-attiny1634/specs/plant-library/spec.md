## MODIFIED Requirements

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

## ADDED Requirements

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
