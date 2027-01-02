# Spec Delta

## ADDED Requirements

### Requirement: Choosing the LED

The page SHALL offer the LEDs that fit the light, its own one first, and SHALL say before a change that the light starts anew. It SHALL show
where the values of the chosen LED come from, and SHALL mark a current above the rated one or beyond the tested range.
With another LED it SHALL NOT offer recordings of the real light.

#### Scenario: Another LED

- **WHEN** another LED is chosen and confirmed
- **THEN** the light starts with it, and the basis of the lumens names the LED's sources

#### Scenario: Above the rated current

- **WHEN** the current per LED is above the rated one
- **THEN** the page shows a mark with both currents

#### Scenario: One LED

- **WHEN** the light has a single LED
- **THEN** no text speaks of several ("6.87 A", not "6.87 A each")

#### Scenario: Narrow list

- **WHEN** a name is too long for the list of lights or LEDs
- **THEN** it loses what stands in brackets, as long as it stays clear which one it is, and never the brand or the maker

#### Scenario: Tier

- **WHEN** the page is open at any size
- **THEN** each entry in the lists of lights and LEDs ends with its tier, the tier of the running light is readable without opening a
  list, and INFO explains it in one sentence, for the own LED too

#### Scenario: Recordings

- **WHEN** a measured light runs with another LED
- **THEN** no recording is offered, and the page says that they belong to the own LED
