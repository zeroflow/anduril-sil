# Spec Delta

## ADDED Requirements

### Requirement: Overflow flag at a write to the counter of timer 1

In phase-correct mode with TOP in ICR1, both emulators SHALL set TOV1 when the CPU writes 0
to TCNT1, and then count up from 0. The test SHALL name the datasheet chapter. The README
SHALL list as open that the datasheet does not name CPU writes.

#### Scenario: Counter restarted

- **WHEN** a test program with TOP at 255 writes 0 to TCNT1, once while the timer counts up and once while it counts down
- **THEN** in both emulators TOV1 is set at the write, and again one period of 510 timer clocks later, within the 8 clocks that the test resolves

### Requirement: Same readings on the 0273

For equal inputs both emulators SHALL show the same battery voltage on
`hank/noctigon-dm11/boost`, within 0.05 V of the input, and temperatures at most 1 °C apart.

#### Scenario: Battery and temperature on the 0273

- **WHEN** the light runs in both emulators at 2.9, 3.3, 3.7 and 4.2 V, and at 25 and 60 °C
- **THEN** the voltage readings are equal and within 0.05 V of the input, and the temperature readings are within 1 °C of each other

### Requirement: Dithered PWM equals the reported level

On `hank/noctigon-dm11/boost` the time mean of the PWM register SHALL equal the reported
15-bit level within 0.1 % of that level, or within one step of the 15 bits where that is
more, in both emulators.

#### Scenario: Mean over a held level

- **WHEN** the light holds levels 30, 70 and 150 with the raw PWM registers reported
- **THEN** the mean of OCR1A times 128 equals `pwm.main` within the limit
