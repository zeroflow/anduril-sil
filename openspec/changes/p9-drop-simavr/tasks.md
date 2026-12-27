# Tasks

"Stop and ask" means: finish what does not depend on it, report the numbers,
and wait. Tasks marked **[user OK]** must not start without the user's
explicit approval. Builds and experiments go under `build/`, one heavy job at a
time; `/tmp` is RAM on this machine.

# Part A: correct and secure yasimavr, simavr still present

## 1. Reference (D2)

- [ ] 1.1 Save verdicts and traces of `asil check` for all lights and backends, and all four `asil compare` reports, under `build/`. Verify that a second run is identical.

## 2. Corrections and programs (avr-emulator-backend, D2, D3)

- [ ] 2.1 Write `timerq.c` for the attiny1616, the avr32dd20 and the attiny1634, then patch 0029. Verify that all three fail without the patch with the values of D2 and pass with it, and that yasimavr's own tests pass.
- [ ] 2.2 Run all suites and comparisons. Verify that X4 and D4S traces equal 1.1, that all goldens pass without an update, and that the D3AA differs only as in D2. **Stop and ask** if anything else changes.
- [ ] 2.3 Write `adcref.c`, `adcrate.c`, `clkmany.c` and `ovfflag.c` for the attiny1634, each with its datasheet chapter looked up. Verify the values of D3. Where simavr fails, list the gap in the README. **Stop and ask** if the datasheet contradicts `ovfflag.c`.
- [ ] 2.4 Turn on the 25-clock rule for the attiny1634 in patch 0030. Verify that `adcref.c` fails without it, and that no trace of any light differs from 2.2.
- [ ] 2.5 Write `clktimer.c` for the attiny1616 (TCB0 across clock changes). Verify that it fails without patch 0025.

## 3. Drafts and last cross-check (D4, D8)

- [ ] 3.1 Copy the four simavr patches of D8 to `docs/upstream/` and write the missing texts, for yasimavr's 0026 to 0030 too. Verify that every patch in `backend/*/patches` has a draft or a stated reason, and that nothing was posted.
- [ ] 3.2 Repeat the comparison of D5 with simavr's corrections as an experiment under `build/`. Verify that `lockout-4c` and `aux-config-7c` agree to 10 us, and record the numbers in D5. **Stop and ask** if a new difference without a cause appears.
- [ ] 3.3 Run all tests. Verify that `git status` is clean after removing `build/` leftovers.
- [ ] 3.4 **[user OK]** Push, PR to `claude/main`, merge on green CI. Then tag the merge `last-with-simavr` and push the tag. Verify that a fresh checkout of the tag runs `asil compare` for the D4K and the D4S.

## 4. Confirm the removal (D1)

- [ ] 4.1 **[user OK]** **Stop and ask:** present D1 with the options B1, B2 and B3. Verify that the answer is recorded in the design. Groups 5 to 8 are for B1; for B2 revise this plan first.

# Part B: remove simavr

## 5. Goldens (sil-suite, D5)

- [ ] 5.1 Make yasimavr the default of the D4K and the D4S. Verify that both suites pass, apart from the two goldens named in D5.
- [ ] 5.2 **[user OK]** Present the 16 goldens as in D5, with the shifts measured again. **Stop and ask** if one differs from D5 without a cause. After approval record them once, in a commit of their own. Verify that a second `asil check` passes without an update, and that the golden files of X4 and D3AA are unchanged.

## 6. Removal (avr-emulator-backend, asil-cli, host-firmware-build, backend-comparison, D6, D7, D9)

- [ ] 6.1 Move the explanation of time, grants and outputs to `bus.cpp`. Verify that nothing in `backend/yasimavr` refers to `backend/simavr`.
- [ ] 6.2 Make the e2e tests that run in both emulators run in yasimavr only. Verify with a list of all programs before and after that none is lost.
- [ ] 6.3 Remove `backend/simavr`, `simavr.lock`, and their parts in build, CLI, manifests and tests, in one commit. Verify the scenarios of "Backend selection", "Compare the two backends of a target" and "Backends chosen by the MCU", and that all traces equal those before the commit.
- [ ] 6.4 Try the way back: revert 6.3 in a scratch branch and compare the D4K. Verify that it works, note the result in D9, and delete the branch.

## 7. CI (sil-ci, D10)

- [ ] 7.1 Change the `sil` matrix to six entries and `compare` to two, remove `TestD4KSuiteYasimavr` and the simavr parts of the setup action. Verify with a YAML lint, and that each e2e test runs in exactly one of `make e2e-golden` and `make e2e-rest`.

## 8. Documents and finish

- [ ] 8.1 Update README (backends, comparison, gaps, open points, the tag), `protocol/PROTOCOL.md`, `docs/initial-idea.md` with the new phase numbers, and the first line of `docs/upstream/README.md`. Verify that every command shown runs, and that `git grep -iw simavr` finds only history, drafts, the note on the tag and the refused name.
- [ ] 8.2 Run all checks, comparisons and tests in a clean container. Verify that X4 and D3AA traces equal those of 2.2, and that `openspec validate p9-drop-simavr --strict` passes.
- [ ] 8.3 **[user OK]** Push and open the PR to `claude/main`. Verify that CI is green, and enter the job times in D10. **Stop and ask** if the D4K entry takes over 5 minutes.

## Workflow follow-up

- **[user OK]** Merge the PR.
- Archive the change and sync the specs.
- Possible next change: the test programs on a real attiny1634 and attiny85.
