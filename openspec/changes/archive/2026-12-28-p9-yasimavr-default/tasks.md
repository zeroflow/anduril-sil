# Tasks

"Stop and ask" means: finish what does not depend on it, report the numbers,
and wait. Tasks marked **[user OK]** must not start without the user's
explicit approval. Builds and experiments go under `build/`, one heavy job at a
time; `/tmp` is RAM on this machine.

# Part A: correct yasimavr (first PR, approved 2026-12-27)

## 1. Reference (D2)

- [x] 1.1 Save verdicts and traces of `asil check` for all lights and backends, and all four `asil compare` reports, under `build/`. Verify that a second run is identical.

## 2. Corrections and programs (avr-emulator-backend, D2, D3)

- [x] 2.1 Write `timerq.c` for the attiny1616, the avr32dd20 and the attiny1634, then patch 0029. Verify that all three fail without the patch with the values of D2 and pass with it, and that yasimavr's own tests pass.
- [x] 2.2 Run all suites and comparisons. Verify that X4 and D4S traces equal 1.1, that all goldens pass without an update, and that the D3AA differs only as in D2. **Stop and ask** if anything else changes.
- [x] 2.3 Write `adcref.c`, `adcrate.c`, `clkmany.c` and `ovfflag.c` for the attiny1634, each with its datasheet chapter looked up. Verify the values of D3. Where simavr fails, list the gap in the README. **Stop and ask** if the datasheet contradicts `ovfflag.c`.
- [x] 2.4 Turn on the 25-clock rule for the attiny1634 in patch 0030 and in simavr. Verify that `adcref.c` fails without it in both, and that no trace of any light differs from 2.2.
- [x] 2.5 Write `clktimer.c` for the attiny1616 and the avr32dd20 (TCB0 across clock changes). Verify that it fails without patch 0025 on the attiny1616 (the avr32dd20 passes either way, D3).

## 3. Drafts and pull request (D8)

- [x] 3.1 Copy the four simavr patches of D8 to `docs/upstream/` and write the missing texts, for yasimavr's 0026 to 0030 too. Verify that every patch in `backend/*/patches` has a draft or a stated reason, and that nothing was posted.
- [x] 3.2 Run all tests. Verify that `git status` is clean after removing `build/` leftovers.
- [x] 3.3 Push, PR to `main`, merge on green CI (approved). Verify that CI on `main` is green. **Stop** if a job is red.

## 4. Decision on part B

- [x] 4.1 **[user OK]** **Stop and ask:** present the open decisions of the design. Verify that the answers are recorded there. Groups 5 to 7 start only after that.

# Part B: yasimavr is the default (second PR, approved 2026-12-28 up to 6.2)

## 5. simavr as second opinion (backend-comparison, D4, D9)

- [x] 5.1 Add the corrections of D9 to simavr. Verify that `ovfflag.c`, `adcrate.c`, `clkmany.c` and `flag.c` fail without them and pass with them, and that the known gaps leave the README.
- [x] 5.2 Add the limit for the typical shift to `asil compare` between two emulators, with Go tests. Verify that all scenarios of the D4K and the D4S pass, and that the comparison fails without 5.1 and without patch 0029 (D4). **Stop and ask** if a scenario fails with all corrections.

## 6. Default and goldens (asil-cli, host-firmware-build, sil-suite, D5, D6)

- [x] 6.1 Make yasimavr the default of the D4K and the D4S. Verify the scenarios of "Backend selection" and "MCU family chosen per target", and that both suites pass, apart from the two goldens named in D5.
- [x] 6.2a **[user OK 2026-12-28]** Apply yasimavr patch 0031 (D11). Verify that `clkmany.c` over 600 periods fails without it and passes with it, that yasimavr's own tests pass, that the suites, goldens and host comparisons of X4 and D3AA pass with their files unchanged, and that their traces move by at most 0.45 ms and 1.8 ms. **Stop** beyond that.
- [x] 6.2 **[user OK 2026-12-28]** Present the 16 goldens as in D5, with the shifts measured again. **Stop and ask** if one differs from D5 without a cause. **Stop and ask** about D11 first. After approval delete the 16 files and record them once, in a commit of their own. Verify that a second `asil check` passes without an update, and that the golden files of X4 and D3AA are unchanged.

## 7. CI, documents and finish (sil-ci, D7, D10)

- [x] 7.1 Run the D4K and D4S suites in yasimavr only in `sil`, and remove `TestD4KSuiteYasimavr`. Verify with a YAML lint, and that each e2e test runs in exactly one of `make e2e-golden` and `make e2e-rest`.
- [x] 7.2 Update README (default, comparison, gaps, open points). Verify that every command shown runs.
- [x] 7.3 Run all checks, comparisons and tests. Verify that X4 and D3AA traces equal those of 6.2a, and that `openspec validate p9-yasimavr-default --strict` passes.
- [x] 7.4 **[user OK 2026-12-28]** Push and open the PR. Verify that CI is green, and enter the job times in D10. **Stop and ask** if the D4K entry takes over 5 minutes.

## Workflow follow-up

- **[user OK 2026-12-28]** Merge the PR on green CI; not if the D4K entry takes over 300 s.
- Archive the change and sync the specs (in the PR, as for P8 and P8b).
- Possible next change: the test programs on a real attiny1634 and attiny85.
