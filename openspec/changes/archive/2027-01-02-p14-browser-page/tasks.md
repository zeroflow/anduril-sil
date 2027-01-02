# Tasks

**Approved 2027-01-02.** Tasks marked **[user OK]** need an explicit approval of their own. Both steps are merged separately.

## 1. Step 1: the page with official firmware (large)

- [x] 1.1 Core: start from state and EEPROM, give both back, time without power, cell swap. Verify by splitting runs: the parts equal the whole. `make browser-check` stays at 82 of 82.
- [x] 1.2 PWM registers in place of a missing level (D5), for the D4K and the 0273. Verify with and without symbols.
- [x] 1.3 `cmd/browserdata`: catalogue, aux pins, channels and model numbers of the lights, by the code that answers `asil catalog`.
- [x] 1.4 The worker: pace, speed, pause, presses, clicks, tailcap, cell, reset, samples. First write the script of operations and its expected result from `asil`, then compare (D2).
- [x] 1.5 Presses with their own time and work in slices (D4). Verify with the test of a press during loading and during the measurement.
- [x] 1.6 The page: build from `ui/web`, choice of light, speed display. Verify in headless Chrome for all seven lights: loads, clicks on, no console error.
- [x] 1.7 Official firmware from the catalogue with its check (D6). Tests use a local copy, CI needs no network for it.
- [x] 1.8 Extend the CI job `browser`; README. Split it, as 2.9 of `p14-shared-plant` demands: built once, compared in two parts, every scenario exactly once.
- [x] 1.9 **[user OK]** Show it on the local network for a trial on a phone.
- [x] 1.10 **[user OK]** Push, PR, merge on green CI. *Approved on 2027-01-02, in one PR with step 2.*

## 2. Step 2: own files and the phone (medium)

- [x] 2.1 Hex reader with model recognition (D7). Verify with files that are damaged, cut off, too large, for another light and for another chip.
- [x] 2.2 Trial start, and the offer to change the light.
- [x] 2.3 Phone layout in `ui/web`: space between a sub-value and the next heading, and the line with two values of the aux LEDs. Verify with screenshots at 360 and 412 px width.
- [ ] 2.4 **[user OK]** Trial on iOS Safari and in Firefox: open, click, hold, speed. *Not done when this change was archived: open. Tests use Chrome only. On a real Android phone the finished page was tried: buttons, hold and layout work.*
- [x] 2.5 **[user OK]** Push, PR, merge on green CI.

## 3. Finish

- [x] 3.1 Run `openspec validate p14-browser-page --strict`.
- [x] 3.2 **[user OK]** Archive this change.
