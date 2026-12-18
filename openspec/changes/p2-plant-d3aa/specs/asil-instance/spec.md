# Spec Delta

## MODIFIED Requirements

### Requirement: Boot inputs

Without a plant, `asil up` SHALL take `--vbat` (default 3.7 V) and
`--temp` (default 25 C), with the ranges of `asil set`, as the inputs the
firmware boots with; `button` SHALL start at 0. Values out of range SHALL
fail with `value_out_of_range` before anything starts. With a plant,
`--vbat` and `--temp` SHALL fail with `invalid_argument`.

#### Scenario: Low battery at boot

- **WHEN** `asil up a --plant none --vbat 3.0` runs
- **THEN** status reports `inputs.vbat` 3.0 from the first boot on, and the boot `in` events carry 3.0

#### Scenario: Fixed inputs with the plant

- **WHEN** `asil up a --vbat 3.0` runs on the D3AA without `--plant none`
- **THEN** it fails with `invalid_argument`, exit status 1, and no instance starts

## ADDED Requirements

### Requirement: Plant mode at up

`asil up` SHALL take `--plant` with `auto` (the default: on when the
target has a light model), `on` or `none`. The plant mode SHALL be fixed
for the life of the instance and reported by `up` and `status`.

#### Scenario: Default on the D3AA

- **WHEN** `asil up a` runs with target `hank/emisar-d3aa`
- **THEN** the result and status report the plant as on

#### Scenario: Default without a light model

- **WHEN** `asil up a --target fake` runs
- **THEN** the instance starts without a plant, and status reports `plant` as `null`

### Requirement: Plant boot inputs

With a plant, `asil up` SHALL take `--battery` (default from the light
model), `--soc` (0 to 1, default 1) and `--ambient` (-40 to 60 C, default
25). The firmware SHALL boot with the battery's no-load voltage at that
state of charge and with the ambient temperature, both nodes starting at
ambient. Values out of range SHALL fail with `value_out_of_range`, and
these flags with `--plant none` with `invalid_argument`.

#### Scenario: Plant at boot

- **WHEN** `asil up a --battery li-ion-14500 --soc 0.5 --ambient 30` runs on the D3AA
- **THEN** the boot `in` events carry the cell's open-circuit voltage at state of charge 0.5, rounded to 1 mV, and `temp` 30

#### Scenario: State of charge out of range

- **WHEN** `asil up a --soc 1.5` runs on the D3AA
- **THEN** it fails with `value_out_of_range`, exit status 1

### Requirement: Plant state in status

`asil status` SHALL report `plant`: `null` without a plant, otherwise the
light model id, battery id, ambient temperature and the current value of
each `plant.*` channel.

#### Scenario: Plant in status

- **GIVEN** a manual D3AA instance with the plant and battery `nimh-aa`, clicked on and stepped 10 s
- **WHEN** `asil status` runs
- **THEN** `plant.battery` is `nimh-aa`, `plant.i_led` is greater than 0, and `plant.soc` is below 1
