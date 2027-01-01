# Spec Delta

## MODIFIED Requirements

### Requirement: Time modes

An instance SHALL run in one of two time modes, chosen at `up` and fixed
for its life. In `realtime` mode (the default), sim time SHALL advance in
step with wall time multiplied by `--speed` (default 1, range 0.01 to 1000).
`asil speed` SHALL change that factor while the instance runs, `asil pause`
SHALL stop sim time and `asil resume` SHALL let it go on from there.
In `manual` mode (`up --manual`), sim time SHALL advance only through
`step` and `press`.

#### Scenario: Manual stands still

- **GIVEN** an instance started with `--manual`
- **WHEN** two `asil status` calls run 2 s of wall time apart with no other command
- **THEN** both report the same sim time

#### Scenario: Real time at speed 10

- **GIVEN** an instance started with `--speed 10`
- **WHEN** 1 s of wall time passes
- **THEN** sim time has advanced by about 10 s

#### Scenario: Pause

- **GIVEN** a `realtime` instance
- **WHEN** `asil pause` runs, 2 s of wall time pass, and `asil resume` runs
- **THEN** sim time goes on from where it stood, and the pause counts as no lag

### Requirement: Step

`asil step DURATION` SHALL advance sim time by DURATION (Go duration
syntax, greater than zero, at most 24 h) and return when the firmware has
run that far. The result SHALL report the new sim time and the number of
output changes in the step. In `realtime` mode, `step` SHALL fail with
`wrong_mode` unless the instance is paused. A `step` or `press` whose caller
goes away SHALL stop advancing time.

#### Scenario: Step in manual mode

- **GIVEN** an instance in manual mode at sim time 0
- **WHEN** `asil step 8s` runs
- **THEN** the result reports sim time 8000000 µs, and status shows the D3AA in power-down standby (`sleep` 3)

#### Scenario: Step in real time

- **WHEN** `asil step 1s` runs against a `realtime` instance
- **THEN** it fails with `wrong_mode`, exit status 1

#### Scenario: Caller goes away

- **WHEN** the caller of `asil step 24h` is interrupted
- **THEN** sim time stops soon after, and the instance takes the next command
