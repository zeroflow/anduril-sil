## 1. Split

- [x] 1.1 `cmd/e2epart` with unit tests: groups by rule, lost and doubled tests are found.
- [x] 1.2 Makefile and workflow: `e2e-rest` in two parts, `test` as the check. Verify with actionlint.
- [x] 1.3 README, spec.

## 2. Verification

- [x] 2.1 Run the old `e2e-rest` and `e2e-golden`, then each new group from an empty build directory. Verify that the same tests and subtests run, with the same results and skips. *177 tests, 132 subtests, no skips, before and after. Local, cold: 532 s in one part, 234 and 331 s in two.*
- [x] 2.2 Verify that a missing part and a test in two parts make the check fail.
- [x] 2.3 CI: note the times. **Stop and report** if a job is red, a test is lost or doubled, or a part takes more than 11 min. *First run: 363 and 422 s, `test` 12 s; before, one job of 547 to 773 s.*
- [x] 2.4 Archive in the PR, merge on green CI (approved 2026-12-31). *The merge follows this commit.*
