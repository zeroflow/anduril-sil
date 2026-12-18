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
number of LEDs in series, the boost efficiency and input current limit,
the thermal parameters, the accepted battery form factors and the default
battery id.

#### Scenario: D3AA has a light model

- **WHEN** `asil up a` runs with target `hank/emisar-d3aa` and no plant flags
- **THEN** the instance runs with the plant and the light model's default battery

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
