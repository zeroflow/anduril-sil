# Spec Delta

## ADDED Requirements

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
