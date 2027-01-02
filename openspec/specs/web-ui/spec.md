# web-ui Specification

## Purpose

An optional web page for a running instance: see what a simulated light does, press its button, swap its cell, and
lay a recording of a real light under the scope. Nobody who does not ask for it pays for it or is exposed by it.

## Requirements

### Requirement: The web server is optional and local by default

`asil up` SHALL open a network port only with `--web`. It SHALL listen on 127.0.0.1 unless `--listen` names another
address. Without `--web`, traces and goldens SHALL be those of a bench without the web UI. There is no login, and the
README SHALL say so.

#### Scenario: Without the flag

- **WHEN** `asil up a` runs without `--web`
- **THEN** the instance listens on no network port

#### Scenario: Default address

- **WHEN** `asil up a --web` runs without `--listen`
- **THEN** the page is served on 127.0.0.1 only, and `up` and `status` name its address

### Requirement: Foreign pages are refused

The server SHALL refuse a Host that is not an IP address, `localhost`, the machine's name or an `--allow-host`, and SHALL
refuse changes and streams that a page of another origin asks for.

#### Scenario: Page of another site

- **WHEN** a page of another site posts to the API or opens the WebSocket or `watch`
- **THEN** it is refused, and the light does not notice

### Requirement: The page does nothing that the CLI cannot

Every operation of the page SHALL have a CLI command, and `docs/web-api.md` SHALL describe the API that the page uses.

#### Scenario: New operation

- **WHEN** a commit adds an operation without a CLI command
- **THEN** a unit test fails

### Requirement: A lost page releases the button

When the connection of a page that holds the button ends or falls silent, the bench SHALL release the button.

#### Scenario: Connection lost during a hold

- **WHEN** the connection is cut while the page holds the button
- **THEN** the button is released within about 3 s

### Requirement: A power cut keeps EEPROM and heat

A cell swap and an open tailcap SHALL end the firmware at once and boot it anew with its EEPROM when power returns. Sim
time and the temperatures of the light SHALL go on.

#### Scenario: Cell swap of a hot light

- **WHEN** the cell of a hot light is swapped
- **THEN** the firmware boots again with its settings, and the head is as hot as before

### Requirement: Another light in the running instance

`asil light TARGET` SHALL go on with another light at the same address. Speed, room temperature and a pause SHALL stay;
the new light SHALL start cold with a full default cell and its own EEPROM. When its firmware cannot be built, nothing
SHALL change; when it does not start, the former light SHALL come back with the settings it had.

#### Scenario: The firmware does not start

- **GIVEN** a paused light at speed 5 with a half empty cell
- **WHEN** the light is changed to one whose firmware does not start
- **THEN** the former light is back, paused, at speed 5 and with the same charge, and the state names the reason

### Requirement: Lumens are marked as an estimate

The page SHALL mark every absolute light value as an estimate and SHALL say what it rests on.

#### Scenario: Reading the basis

- **WHEN** the mark beside the lumens is selected
- **THEN** the page shows what the value rests on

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
