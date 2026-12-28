## 1. Build once

- [x] 1.1 `build.sh`: `--key`, `--emulator`, compiler in the key. Verify that another compiler gives another name.
- [x] 1.2 Workflow and setup action. Verify with actionlint, and that every test, suite and comparison still runs once.
- [x] 1.3 README, spec.
- [x] 1.4 `build.sh` compiles in parallel. Verify that the libraries stay the same and a compile error still stops the build.

## 2. Verification

- [x] 2.1 Local gate: `make test`, `make test-c`, `make e2e-rest`, `make e2e-golden`, yasimavr's own tests.
- [x] 2.2 A broken patch on a temporary branch: `yasimavr` and every waiting job are red.
- [x] 2.3 CI times cold and warm, per job and in total. **Stop and report** if the total gets worse.
- [x] 2.4 **[user OK 2026-12-28]** Total not worse, cold or warm: archive in the PR, merge on green CI.
