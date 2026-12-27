# Spec Delta

## MODIFIED Requirements

### Requirement: MCU family chosen per target

The build SHALL take the MCU from the target's own configuration. The MCU
SHALL select the backend: the host build with that MCU's device header,
register model and defines for the avr32dd20 and the attiny1616, the AVR
emulator simavr for the attiny1634 and the attiny85. For all four the build SHALL also offer
yasimavr, on request. The build record SHALL name the backend. A
target whose MCU has no backend, or not the requested one, SHALL fail before
compiling, naming the MCU.

#### Scenario: Build the 0461 target

- **WHEN** the build runs for target `fireflies/lume-x1/attiny1616`
- **THEN** it produces an executable that reports that target, with zero compile errors and every layout check of the attiny1616 header passing

#### Scenario: Unsupported MCU

- **WHEN** the build runs for a target whose MCU has no backend
- **THEN** it fails with a message naming that MCU, and produces no executable

#### Scenario: Emulated MCU

- **WHEN** the build runs for target `hank/emisar-d4k-3ch`
- **THEN** it produces an executable that reports that target, and the build record names the emulator backend

#### Scenario: UBSan on an emulated target

- **WHEN** the UBSan variant is requested for `hank/emisar-d4k-3ch`
- **THEN** the build fails with a message that the variant exists for host builds only

#### Scenario: Both backends of the X4

- **WHEN** the build runs for `fireflies/lume-x1/attiny1616` without a backend and then with the AVR backend
- **THEN** both executables exist side by side, the first is the host build, and each build record names its backend

#### Scenario: Backend not available

- **WHEN** the host backend is requested for `hank/emisar-d4k-3ch`
- **THEN** the build fails with a message naming `attiny1634`, and produces no executable

#### Scenario: Device header missing

- **GIVEN** a fork checkout without the attiny1616 device pack
- **WHEN** the build runs for the 0461 target
- **THEN** it fails with a message naming the missing pack and how to install it

#### Scenario: AVR output unchanged for 0461

- **WHEN** the 0461 target is built with avr-gcc from upstream `trunk` and from the lock commit
- **THEN** both `.hex` files are byte-identical

#### Scenario: Both backends of the D3AA

- **WHEN** the build runs for `hank/emisar-d3aa` without a backend and then with the AVR backend
- **THEN** both executables exist side by side, the first is the host build, and each build record names its backend

#### Scenario: Both emulators of the D4K

- **WHEN** the build runs for `hank/emisar-d4k-3ch` without a backend and then with `yasimavr`
- **THEN** both executables exist side by side, the first uses simavr, and each build record names its emulator

#### Scenario: Both emulators of the D4S

- **WHEN** the build runs for `hank/emisar-d4s` without a backend and then with `yasimavr`
- **THEN** both executables exist side by side with the same image hash, the first uses simavr, and each build record names its emulator

## ADDED Requirements

### Requirement: Exactly the requested target is built

The AVR image SHALL come from the requested target alone, also when the names
of other targets contain its name. An image for another MCU than the target's
SHALL fail the build.

#### Scenario: Name that other lights share

- **WHEN** the build runs for `hank/emisar-d4s`, while the fork also has `hank/emisar-d4s/219` and `hank/emisar-d4sv2`
- **THEN** the image reports model 0131 and is for the attiny85

#### Scenario: Other targets unchanged

- **WHEN** the D4K, the D3AA and the X4 are built for their emulators
- **THEN** their image hashes equal those before this change
