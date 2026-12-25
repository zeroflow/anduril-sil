## MODIFIED Requirements

### Requirement: MCU family chosen per target

The build SHALL take the MCU from the target's own configuration. The MCU
SHALL select the backend: the host build with that MCU's device header,
register model and defines for the avr32dd20 and the attiny1616, the AVR
emulator for the attiny1634. The build record SHALL name the backend. A
target whose MCU has no backend SHALL fail before compiling, naming the
MCU.

#### Scenario: Build the 0461 target

- **WHEN** the build runs for target `fireflies/lume-x1/attiny1616`
- **THEN** it produces an executable that reports that target, with zero compile errors and every layout check of the attiny1616 header passing

#### Scenario: Unsupported MCU

- **WHEN** the build runs for a target with an attiny85
- **THEN** it fails with a message naming `attiny85`, and produces no executable

#### Scenario: Emulated MCU

- **WHEN** the build runs for target `hank/emisar-d4k-3ch`
- **THEN** it produces an executable that reports that target, and the build record names the emulator backend

#### Scenario: UBSan on an emulated target

- **WHEN** the UBSan variant is requested for `hank/emisar-d4k-3ch`
- **THEN** the build fails with a message that the variant exists for host builds only

#### Scenario: Device header missing

- **GIVEN** a fork checkout without the attiny1616 device pack
- **WHEN** the build runs for the 0461 target
- **THEN** it fails with a message naming the missing pack and how to install it

#### Scenario: AVR output unchanged for 0461

- **WHEN** the 0461 target is built with avr-gcc from upstream `trunk` and from the lock commit
- **THEN** both `.hex` files are byte-identical
