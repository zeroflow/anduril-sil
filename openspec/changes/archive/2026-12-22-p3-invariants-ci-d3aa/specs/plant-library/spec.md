# Spec Delta

## ADDED Requirements

### Requirement: Light model declares the aux RGB pins

A light model SHALL be able to declare passive aux RGB outputs: for red,
green and blue, the port and pin that the firmware drives. Off is an
output low, low is an input with pull-up, high is an output high. The
suite SHALL read the shown aux colour through this declaration.

#### Scenario: D3AA aux

- **WHEN** the D3AA light model is loaded
- **THEN** it declares red PA3, green PA2 and blue PA0, and the suite decodes a lockout blink frame at 3.75 V as cyan

#### Scenario: Invalid pin

- **WHEN** an aux declaration names a channel that the target does not report, or a pin outside 0 to 7
- **THEN** loading fails with `invalid_model`, naming the file and the key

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
