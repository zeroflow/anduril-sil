# Spec Delta

## ADDED Requirements

### Requirement: Same readings on the D1

For equal inputs both emulators SHALL show the same battery voltage on
`hank/emisar-d1v2/nofet`, within 0.05 V of the input, and temperatures at most 1 °C apart.

#### Scenario: Battery and temperature on the D1

- **WHEN** the light runs in both emulators at 2.8, 2.9, 3.3, 3.7 and 4.2 V, and at 25 and 60 °C
- **THEN** the voltage readings are equal and within 0.05 V of the input, and the temperature readings are within 1 °C of each other

### Requirement: Outputs of the D1

On `hank/emisar-d1v2/nofet` the bench SHALL report compare value and period of the LED's PWM
and the op-amp's enable pin, in both emulators.

#### Scenario: Every level of the smooth ramp

- **WHEN** the light ramps from the floor to the ceiling
- **THEN** at every level that lasts more than 10 ms OCR1A and ICR1 hold the values of the firmware's ramp tables, and PB0 is high
