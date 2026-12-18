# Spec Delta

## MODIFIED Requirements

### Requirement: Set inputs

`asil set CH=V ...` SHALL set one or more input channels, `button` (0 or 1),
`vbat` (volts, 0 to 10) and `temp` (degrees Celsius, -40 to 150), all at
the same sim time and in the order given. While a plant runs, `vbat` and
`temp` SHALL fail with `wrong_mode`. An unknown channel SHALL fail
with `unknown_channel` and an out-of-range or non-numeric value with
`value_out_of_range`; on any failure no value SHALL be applied. The result
SHALL report the sim time at which the values took effect.

#### Scenario: Set battery and temperature

- **GIVEN** an instance started with `--plant none`
- **WHEN** `asil set vbat=3.2 temp=45` runs
- **THEN** both values take effect at the same sim time, and status reports them in `inputs`

#### Scenario: One bad value

- **GIVEN** an instance started with `--plant none`
- **WHEN** `asil set vbat=3.2 temp=hot` runs
- **THEN** it fails with `value_out_of_range`, and `inputs.vbat` is unchanged

#### Scenario: Plant owns the battery voltage

- **GIVEN** a D3AA instance with the plant
- **WHEN** `asil set vbat=3.0` runs
- **THEN** it fails with `wrong_mode`, exit status 1, and the inputs are unchanged

## ADDED Requirements

### Requirement: Ambient temperature

While a plant runs, `asil set ambient=V` SHALL set the plant's ambient
temperature (degrees Celsius, -40 to 60) at the same sim time as the
other values of the command. Without a plant, `ambient` SHALL fail with
`wrong_mode`.

#### Scenario: Warmer ambient

- **GIVEN** a manual D3AA instance with the plant at 25 C ambient, cooled down
- **WHEN** `asil set ambient=40` runs and sim time is stepped by 30 min
- **THEN** status reports ambient 40, and `plant.t_driver` is within 1 C of 40

#### Scenario: Ambient without a plant

- **GIVEN** an instance started with `--plant none`
- **WHEN** `asil set ambient=30` runs
- **THEN** it fails with `wrong_mode`, exit status 1
