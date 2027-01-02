# browser-core Specification

## Purpose

Emulator and plant of the bench as WebAssembly, so that a browser can run a light without a server. `asil` stays the
reference.

## Requirements

### Requirement: The bench core runs without a server

The browser core SHALL hold the emulator yasimavr, the run loop of the AVR backend and the plant in one WebAssembly
module per chip. At run time it SHALL need neither Python nor a socket, a second process or threads. It SHALL take
firmware image, symbols, model and board line as data, so that one module serves every light with its chip.

#### Scenario: Two lights with one chip

- **WHEN** the module for the attiny1634 gets the image and the model of the Emisar D1, and another instance those of the D4v2
- **THEN** both boot and turn on with a click

#### Scenario: Image without symbols

- **WHEN** an image is started without symbols
- **THEN** it runs, and level, state name and the firmware's readings are reported as unknown

### Requirement: The core gives the trace of asil

For every light with a suite, the core SHALL give the same trace as `asil run` with yasimavr for every scenario of that
suite, with the same image: register changes, state names, plant values and inputs, each with its sim time.

#### Scenario: Every light

- **WHEN** the comparison runs for the seven lights
- **THEN** every trace is byte-identical to that of `asil run`

#### Scenario: A difference

- **WHEN** one value or one time differs
- **THEN** the comparison fails and names light, scenario and the first line that differs

### Requirement: The chip description comes from the emulator

The core's description of a chip SHALL be generated at build time from the one that the AVR backend uses, with the same
patches. A property that the generator does not know SHALL stop the build.

#### Scenario: A patch changes a chip

- **WHEN** a yasimavr patch changes a register of the attiny1616
- **THEN** the next build of the core has the change, without an edit in `browser/`

### Requirement: A boot can go on from a state

The core SHALL boot with a given EEPROM and a given state of the plant, and SHALL give both back. It SHALL let the plant
go on while the light has no power.

#### Scenario: Reset

- **WHEN** state and EEPROM of one instance are given to a new one
- **THEN** temperatures, charge and settings are the same to the last bit

### Requirement: A light without symbols gives light

The core SHALL give the plant the PWM registers where a light's level has no symbol.

#### Scenario: Turbo of the D4K without symbols

- **WHEN** an image of the D4K runs without symbols and goes to turbo
- **THEN** lumens and head temperature after a minute are within 1 % of those with symbols

### Requirement: Same trace with another LED

For every light the core SHALL give the same trace as `asil run` with at least one LED other than its own.

#### Scenario: Another LED for every light

- **WHEN** the comparison runs a plant scenario of each of the seven lights with another LED
- **THEN** every trace is byte-identical to that of `asil run`
