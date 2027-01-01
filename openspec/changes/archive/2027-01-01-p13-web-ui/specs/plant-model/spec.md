# Spec Delta

## ADDED Requirements

### Requirement: Output factor of a light

A light model SHALL accept a factor from 0.5 to 2 on the reported lumens. It SHALL change `plant.lumens` only:
the optical power that does not heat the head, temperatures, currents and the firmware's inputs SHALL be those
without the factor. Lights without it SHALL behave exactly as before.

#### Scenario: Same heat with a factor

- **WHEN** a light heats up and cools down with its factor, and again without it
- **THEN** every plant value but `plant.lumens` is the same at every tick, and `plant.lumens` differs by the factor

#### Scenario: Factor out of range

- **WHEN** a light model has a factor below 0.5 or above 2
- **THEN** loading fails and names the key
