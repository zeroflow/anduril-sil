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
