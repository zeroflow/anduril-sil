# host-firmware-build Specification

## Purpose

Turns a pinned commit of the Anduril fork and one target configuration into
a host (x86-64 Linux) executable that runs the real, unmodified UI and FSM
sources against a simulated MCU, without changing what AVR builds produce.

## Requirements

### Requirement: Build one target from a pinned fork commit

anduril-sil SHALL build the firmware for a target from the fork commit named
in its lock file. It SHALL produce one host executable per target and record
the commit and target in the build output. The build SHALL NOT modify the
working tree, index or branches of the Anduril checkout it reads from.

#### Scenario: Build the D3AA target

- **WHEN** the build runs for target `hank/emisar-d3aa` with the lock file pointing at a `sil-host` commit
- **THEN** it produces an executable for that target and a build record that names the commit and the target

#### Scenario: Checkout left untouched

- **GIVEN** the Anduril checkout has a different branch checked out and uncommitted or untracked files
- **WHEN** the build runs
- **THEN** `git status` and the checked-out branch of that checkout are the same before and after

### Requirement: Sources compile as one translation unit with Anduril's semantic flags

The host build SHALL compile `ui/anduril/anduril.c` as one translation unit,
with the flags from `bin/build.sh` that change semantics (`-std=gnu99`,
`-fgnu89-inline`, `-fshort-enums`, `CFG_H`, model number, MCU name). It SHALL
leave out only AVR-specific flags. With Anduril's own warning level it SHALL
build with zero errors.

#### Scenario: Semantic flags present

- **WHEN** the D3AA host build runs
- **THEN** the compile command of the firmware unit contains `-std=gnu99 -fgnu89-inline -fshort-enums` and the target's `CFG_H`, and the build reports zero errors

### Requirement: Register accesses land in the register mock

Every peripheral register access the firmware makes, in struct form
(`PORTA.OUT`) or SFR form (`PORTA_OUT`), SHALL address the simulated
register file at the device's documented address. The device header SHALL be
derived from the DFP header at build time, and the build SHALL report every
literal address it did not redirect along with its reason.

#### Scenario: No fixed-address access left

- **WHEN** the device header is derived for avr32dd20
- **THEN** no peripheral instance or SFR macro in it dereferences a literal address outside the register mock, and the report lists each remaining literal with a reason class

### Requirement: Register layout is proven at build time

The build SHALL contain a compile-time check for every pair of a peripheral
struct member and its SFR address, asserting the member's offset and size.
A layout mismatch SHALL fail the build.

#### Scenario: Layout mismatch fails the build

- **GIVEN** one expected SFR address in the derived checks is altered
- **WHEN** the build runs
- **THEN** the build fails and names the affected register

#### Scenario: Unmodified DFP header passes

- **WHEN** the build runs against the DFP header of avr32dd20
- **THEN** all layout checks pass and the build reports their count

### Requirement: Fork hooks are no-ops outside the host build

The fork SHALL add exactly the hooks the host build needs (`HOST_SPIN()` in
busy-waits on ISR-set flags, `HOST_IDLE()` after each main-loop pass). They
SHALL default to empty expansions. The AVR hex for a target SHALL be
byte-identical with and without the fork changes.

#### Scenario: AVR output unchanged

- **WHEN** the D3AA target is built with avr-gcc from `trunk` @ `71fe301` and from the `sil-host` commit
- **THEN** both `.hex` files are byte-identical

#### Scenario: Hook list is complete for the target

- **WHEN** the D3AA sources are searched for loops that wait on a flag only an ISR sets
- **THEN** every such loop reached by the D3AA build calls `HOST_SPIN()`

### Requirement: Host build runs under undefined-behaviour checks

The host build SHALL have a variant with UBSan in abort-on-error mode, and
the end-to-end scenarios SHALL pass with it.

#### Scenario: Scenario under UBSan

- **WHEN** the D3AA end-to-end scenario runs on the UBSan variant
- **THEN** it completes with no sanitizer report and the same trace as the plain build

### Requirement: Lock names a public fork

The lock file SHALL name the fork's public clone URL next to the commit.
The commit SHALL be reachable from that URL. When a local checkout is
configured, the build SHALL read the commit from it instead.

#### Scenario: Fresh machine

- **GIVEN** a machine with no Anduril checkout
- **WHEN** the fork is cloned from the lock's URL and the build runs with that clone
- **THEN** the lock commit is found and the build succeeds

### Requirement: Patched builds

A build SHALL accept a patch file and a direction (forward or reverse).
It SHALL apply the patch to the exported sources of the lock commit
before compiling. It SHALL record the patch's content hash and direction
in the build record. It SHALL keep the result apart from the unpatched
build of the same target.

#### Scenario: Reverse an upstream fix

- **WHEN** the D3AA is built with the patch of upstream `4154e46` in reverse
- **THEN** the build record names the lock commit, the patch hash and `reverse`, and the unpatched D3AA build is unchanged

#### Scenario: Patch does not apply

- **WHEN** a patch does not apply cleanly to the lock commit
- **THEN** the build fails with a message naming the patch and the rejected file, and produces no executable

### Requirement: MCU family chosen per target

The build SHALL take the MCU from the target's own configuration. The MCU SHALL
select the backends, the default first: the host build and yasimavr for the avr32dd20
and the attiny1616, yasimavr and simavr for the attiny1634 and the attiny85. The build
record SHALL name the backend. A target whose MCU has no backend, or not the requested
one, SHALL fail before compiling, naming the MCU.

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

- **WHEN** the build runs for `hank/emisar-d4k-3ch` without a backend and then with `simavr`
- **THEN** both executables exist side by side, the first uses yasimavr, and each build record names its emulator

#### Scenario: Both emulators of the D4S

- **WHEN** the build runs for `hank/emisar-d4s` without a backend and then with `simavr`
- **THEN** both executables exist side by side with the same image hash, the first uses yasimavr, and each build record names its emulator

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

### Requirement: Variant in a subdirectory

For a target whose own directory names no MCU, the build SHALL take the MCU from the
nearest parent directory that names one, as Anduril's build does.

#### Scenario: Variant without its own MCU file

- **WHEN** the build runs for `hank/noctigon-dm11/boost`, whose MCU is named only in the directory of `hank/noctigon-dm11`
- **THEN** it produces an executable for the attiny1634 that reports model 0273

#### Scenario: Hashes of other targets

- **WHEN** all other targets of the bench are built
- **THEN** their image hashes equal those before this change
