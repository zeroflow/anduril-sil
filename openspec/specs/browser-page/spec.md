# browser-page Specification

## Purpose

The bench as a page: a light runs in the browser, with official or own firmware, without a bench behind it.

## Requirements

### Requirement: The page runs a light without a bench

The page SHALL run each light that has a plant model and an AVR image, with nothing but static files from its server.
It SHALL offer the operations of `asil up --web` except the change of a model file. Values that it cannot know SHALL be
shown as unknown.

#### Scenario: First click

- **WHEN** the page is opened, the light is chosen and the button is clicked
- **THEN** the light turns on, and lumens, heat and cell go on as in `asil`

#### Scenario: Cell swap of a hot light

- **WHEN** the cell is swapped after a minute of turbo
- **THEN** the firmware boots, the head is as hot as before, and the light's settings are kept

#### Scenario: Official firmware

- **WHEN** level and UI mode are not known for the image
- **THEN** the page shows both as unknown, and light, heat, cell, aux and sleep as always

### Requirement: The operations agree with asil

The same operations at the same sim times SHALL give the same trace, click list and marks in the page's worker and in
`asil`.

#### Scenario: Script of operations

- **WHEN** a script with clicks, a hold, a speed change, a pause, an open tailcap and a cell swap runs in both
- **THEN** traces, clicks and marks are equal

### Requirement: A press keeps its length

A press SHALL reach the firmware with the length that it had in wall time, times the speed, also when the page was busy.

#### Scenario: Press while the page measures

- **WHEN** the button is pressed for 100 ms while the worker measures the speed
- **THEN** the click list shows about 100 ms and the light turns on

#### Scenario: Page hidden during a hold

- **WHEN** the page is hidden or loses the pointer while the button is held
- **THEN** the button is released

### Requirement: Official firmware is checked

The page SHALL run a file of the catalogue only if its SHA-256 is the one in the catalogue's manifest.

#### Scenario: Damaged download

- **WHEN** the downloaded file has another sum
- **THEN** it is not started, and the page says why

#### Scenario: No network

- **WHEN** the catalogue cannot be read
- **THEN** the page says so and offers to load an own file

### Requirement: Own firmware

The page SHALL run an own `.hex` for one of its chips. It SHALL take the light from the model number in the image and ask
where that gives none. The file SHALL not leave the browser.

#### Scenario: File of another light

- **WHEN** the D1 runs and a file for the D4v2 is loaded
- **THEN** the page offers to change to the D4v2

#### Scenario: File that does not start

- **WHEN** a file with valid checksums crashes within its first second
- **THEN** the page shows the reason, and the light that ran before goes on

#### Scenario: Cut off file

- **WHEN** the file has no end record
- **THEN** it is refused, and the page names the reason

### Requirement: Choosing the LED in the browser

The browser page SHALL offer the same LEDs for a light as `asil`, with the same sources and marks, and a change SHALL have the same
effect as in `asil`.

#### Scenario: Same choice

- **WHEN** the lists of LEDs for every light are compared
- **THEN** page and `asil` offer the same ones

#### Scenario: Script with a change of the LED

- **WHEN** the script of operations runs before and after a change of the LED in both
- **THEN** traces, clicks and marks are equal
