# Spec Delta

## ADDED Requirements

### Requirement: Optional flux loss of an LED model

An LED model SHALL be able to give its flux loss per kelvin of head
temperature above 25 C. A negative value SHALL be invalid.

#### Scenario: Negative loss

- **WHEN** an LED model gives a negative flux loss
- **THEN** loading fails with `invalid_model`, naming the file and the key

### Requirement: Optional body of a light model

A light model SHALL be able to give a body: its heat capacity and its
conductance to the head. One without the other, a value that is not positive,
or a time constant below the plant's stability limit SHALL be invalid.

#### Scenario: Incomplete body

- **WHEN** a light model gives the heat capacity of the body but no conductance
- **THEN** loading fails with `invalid_model`, naming the file and the missing key
