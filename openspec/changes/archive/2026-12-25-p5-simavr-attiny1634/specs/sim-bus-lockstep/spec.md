## MODIFIED Requirements

### Requirement: Output channel set

The output channels SHALL be the target's register outputs
(`reg.<register>`, covering pin direction and level, pin control, PWM, DAC,
voltage reference, clock prescaler and ADC control), `sleep` (0 awake,
1 idle, 2 standby, 3 power-down) and the debug channels `dbg.state` and
`dbg.level`. An output whose PWM register an interrupt dithers SHALL be
reported as `pwm.<output>` with the level that the firmware dithers to,
instead of the register. The `chan` manifest SHALL list each one.

#### Scenario: Main LED on after a click

- **WHEN** the D3AA scenario clicks the button from standby
- **THEN** the trace contains `out` changes for the DAC data register (nonzero), the HDR pin (PD5 high) and the boost enable pin (PA6 high), each with its sim time

#### Scenario: Dithered PWM

- **WHEN** the D4K holds a constant level at which its interrupt alternates the PWM register between two values
- **THEN** the trace shows one value on `pwm.main2` for that level and no further changes while the level is held

#### Scenario: Aux colour

- **WHEN** the D3AA firmware shows an aux colour in its post-off voltage display
- **THEN** the output changes of the red, green and blue aux channels (port pins, or the PWM compare registers on a target that draws the display as PWM, such as the D3AA) match the colour the firmware selected, in write order
