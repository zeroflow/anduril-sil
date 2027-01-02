# Tasks

"Stop and ask" means: finish what does not depend on it, report the numbers, and wait. Tasks marked **[user OK]** must
not start without the owner's explicit approval. Builds go under `build/`, one heavy job at a time. Step 1 and step 2
are merged separately.

## 1. Step 1: one plant in C++ (plant-model; medium)

- [x] 1.1 Save verdicts and traces of `asil check` for all lights and backends, and all `asil compare` reports, from the unchanged tree.
- [x] 1.2 Write the check files from the Go plant (D5): every light with every cell it takes, random register changes in a fixed order, plus cell swap, room temperature and firmware restart, and the streams of the `plant-*` scenarios. Verify that two runs write the same files.
- [x] 1.3 Port the physics with its own `exp` and the compiler guards (D2, D3). Verify the check files natively, and the same run under the address and undefined-behaviour sanitizers.
- [x] 1.4 Write the resolved model as a list of numbers (D4). Verify with a test that a field of the model that the list leaves out is noticed.
- [x] 1.5 Put the C++ plant behind the Go API: step, observe, cell, room temperature, sensor error, restart, the pure function for currents. Verify that no caller outside `internal/plant` changes, and that many plants in parallel give the states they give alone (D1).
- [x] 1.6 Move the tests of inner functions to the C++ interface. Verify that no expected value changes; if one must, stop and ask.
- [x] 1.7 Remove the Go physics. Verify the message without a compiler, and that `asil` needs no new shared library but the C library's own.
- [x] 1.8 Repeat 1.1. Verify that all traces, verdicts and reports are byte-identical. If one differs, stop and ask (D9).
- [x] 1.9 Run unit, e2e and browser tests, among them the recordings of real lights. Note the plant's time per step before and after.
- [x] 1.10 Update README (prerequisites) and `plant/README.md`.
- [x] 1.11 **[user OK]** Push, PR, merge on green CI. *Approved on 2027-01-02, in one PR with step 2.*

## 2. Step 2: the browser core (browser-core, sil-ci; medium)

- [x] 2.1 Give `bus.cpp` its seam for image and symbols from memory (D6). Verify that all AVR traces stay byte-identical.
- [x] 2.2 Add the chip generator for all four chips; it stops at a property it does not know. Verify each chip natively against the backend before WebAssembly comes in.
- [x] 2.3 Add the core and its build: four modules with the pinned Emscripten, and the data file with all lights and cells. Note size and build time.
- [x] 2.4 Verify the check files of 1.2 in Node.
- [x] 2.5 Add the Node runner for scenario files and the comparison with `asil run`. Verify that it fails on a changed value, a changed time and a missing line.
- [x] 2.6 Compare all scenarios of all lights. Verify that every trace is byte-identical; if one differs and it is not a mistake, stop and ask (D7). Note the speed in turbo for each light.
- [x] 2.7 Verify an image without symbols.
- [x] 2.8 Confirmed by the owner on 2027-01-01: no other job needs the browser job (D8).
- [x] 2.9 Add the CI job. Note its duration; split it by light if it is the longest of the workflow.
- [x] 2.10 Document build and comparison in the README. Correct "The way to the page" with what was learned.
- [x] 2.11 **[user OK]** Push, PR, merge on green CI.

## 3. Finish

- [x] 3.1 Run `openspec validate p14-shared-plant --strict`.
- [x] 3.2 Write the change for step 3, with the short-press requirement and the phone layout from the design, and ask for approval.
- [x] 3.3 **[user OK]** Archive this change.
