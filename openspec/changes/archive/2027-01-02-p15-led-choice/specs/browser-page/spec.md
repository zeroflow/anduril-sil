# Spec Delta

## ADDED Requirements

### Requirement: Choosing the LED in the browser

The browser page SHALL offer the same LEDs for a light as `asil`, with the same sources and marks, and a change SHALL have the same
effect as in `asil`.

#### Scenario: Same choice

- **WHEN** the lists of LEDs for every light are compared
- **THEN** page and `asil` offer the same ones

#### Scenario: Script with a change of the LED

- **WHEN** the script of operations runs before and after a change of the LED in both
- **THEN** traces, clicks and marks are equal
