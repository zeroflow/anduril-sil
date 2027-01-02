# Spec Delta

## ADDED Requirements

### Requirement: The own LED changes nothing

A light with its own LED, chosen by name or not at all, SHALL give bit by bit the plant values it gave before LEDs could be chosen.

#### Scenario: Every light with its own LED

- **WHEN** the plant scenarios of all seven lights run before and after the change
- **THEN** every trace is byte-identical

### Requirement: Light values with another LED

With another LED, a light SHALL keep the values of its driver, wiring and heat. The correction of its lumens and the basis of
its lumens SHALL NOT be used; the loss in its optic SHALL be applied to LED models that give the light of the bare LED, and
SHALL stay in the head as heat.

#### Scenario: Correction not carried over

- **GIVEN** a light with an output factor
- **WHEN** it runs with another LED
- **THEN** its lumens are those of the LED times the light's optic loss, without the output factor

#### Scenario: LED voltage sets the current behind a FET

- **WHEN** the Emisar D4v2 (FET+1) runs in turbo on a full cell with its own LED and with the 519A
- **THEN** the current differs as the two voltage curves say, and is higher with the 519A
