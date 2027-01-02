# plant-model delta

## ADDED Requirements

### Requirement: One physics for every user of the plant

Cell, LED, driver and heat SHALL be computed by one implementation. `asil`, its invariants and displays, and the
browser core SHALL use it. Model files SHALL be read and checked in one place, and every user SHALL get the resolved
model from there.

#### Scenario: A model value changes

- **WHEN** a value in a light's model file changes
- **THEN** `asil` and the browser core built from that tree both use the new value, and no other file was edited

#### Scenario: Cell swap

- **WHEN** the cell of a hot light is swapped for one of another type
- **THEN** voltage and resistance are those of the new cell, and the temperatures go on from where they were

### Requirement: Plant numbers do not depend on the machine

The same model and the same register changes SHALL give the same state to the last bit on every x86-64 CPU and as
WebAssembly. A build with compiler settings that would change it SHALL fail.

#### Scenario: Check files

- **GIVEN** the recorded register changes and states of each light
- **WHEN** they are replayed natively and as WebAssembly
- **THEN** every recorded state is reproduced bit by bit

#### Scenario: Fused arithmetic switched on

- **WHEN** the plant is compiled with fused multiply-add or fast math switched on for it
- **THEN** the build stops and names the reason

### Requirement: Plants are independent of each other

Several plants in one process SHALL not influence each other, also when they are created, stepped and dropped at the
same time.

#### Scenario: Parallel plants

- **WHEN** many plants of different lights are created and stepped at the same time
- **THEN** each gives the states it gives alone, and the process does not crash

### Requirement: A missing compiler is named

Where no C++ compiler is available, building `asil` SHALL fail with a message that says that the plant needs one. It
SHALL not fall back to another plant.

#### Scenario: Build without cgo

- **WHEN** `CGO_ENABLED=0 go build ./cmd/asil` runs
- **THEN** it fails, and the message names the C++ compiler
