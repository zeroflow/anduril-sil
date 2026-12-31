## 1. Split

- [x] 1.1 Measure the golden group per test. *12 tests, 465 s from an empty build directory, the longest 60 s: no test dominates.*
- [x] 1.2 `golden:K/N` and the order by kind in `internal/e2epart`, with unit tests.
- [x] 1.3 Makefile and workflow: `e2e-golden` in two parts. Verify with actionlint.
- [x] 1.4 README, spec.

## 2. Verification

- [x] 2.1 Run the four parts, each from an empty build directory. Verify that the same tests and subtests run as before both splits, with the same results and skips. *177 tests, 132 subtests, no skips, before and after. Local, cold: golden 232 and 248 s, rest 287 and 290 s.*
- [x] 2.2 Verify that a missing, a doubled and a failing golden part make the check fail.
- [x] 2.3 CI: note the times. **Stop and report** if a job is red, a test is lost or doubled, a golden changes, or a part takes more than 11 min. *First run: golden 337 and 379 s, rest 479 and 382 s; the runner of the 479 s was 1.5 times slower than the local run, the others 1.2 to 1.4 times.*
- [x] 2.4 Archive in the PR, merge on green CI (approved 2026-12-31). *The merge follows this commit.*
