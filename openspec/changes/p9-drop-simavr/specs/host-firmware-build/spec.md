# Spec Delta

## ADDED Requirements

### Requirement: Backends chosen by the MCU

The build SHALL take the MCU from the target's own configuration. The MCU SHALL
select the backends: the host build with that MCU's device header, register model and
defines for the avr32dd20 and the attiny1616, and the AVR image in yasimavr for these
two on request and for the attiny1634 and the attiny85 always. The build record SHALL
name the backend and the emulator. A target whose MCU has no backend, or not the
requested one, SHALL fail before compiling, naming the MCU.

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

#### Scenario: Removed emulator

- **WHEN** the build runs for `hank/emisar-d4k-3ch` with the backend `simavr`
- **THEN** it fails with a message naming the backends of that target, and produces no executable

## REMOVED Requirements

### Requirement: MCU family chosen per target

**Reason**: Two scenarios build two emulators of one target.

**Migration**: "Backends chosen by the MCU" replaces it with the other scenarios unchanged.
