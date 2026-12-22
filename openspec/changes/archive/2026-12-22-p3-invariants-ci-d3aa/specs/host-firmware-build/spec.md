# Spec Delta

## ADDED Requirements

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
