# Tasks

Approved 2027-01-02: all three steps, as local commits. **[user OK]** marks what still needs the maintainer's word.

## 1. Choice in `asil` (medium; result: any scenario and instance can run with the 519A)

- [x] 1.1 Record the number lists of the seven lights and the hashes of all their plant traces before any change; a test
      compares the lists bit by bit. Verify: the test passes, and fails when one LED value is changed.
- [x] 1.2 LED files: new keys (D1) in loader and the five existing files, without changing a value. Verify: tests for each
      missing or wrong key; 1.1 passes.
- [x] 1.3 Lights: `voltage_v`, `optic`; fitting rules and `led_incompatible` with its messages (D3, D4).
      Verify: table test over all lights and LEDs, 3 V, 6 V and 12 V.
- [x] 1.4 Resolve a light with another LED: optic loss in, `output_factor` and `lumens_basis` out (D3). Verify: unit tests
      for lumens and for heat; 1.1 passes.
- [x] 1.5 `cmd/ledtable` with raw points, and the general 519A from the Nichia datasheet plus the test above it (D2).
      Verify: the command reproduces the file; at 1.4 A it meets the datasheet's typical values.
- [x] 1.6 `asil up --led`, `plant.led` in scenarios, `asil light --led`, LED list and range in state and catalogue (D5, D6),
      `docs/web-api.md`, `plant/README.md`. Verify: CLI and lifecycle tests, also for a failed start.
- [x] 1.7 All plant traces equal those of 1.1; `asil check` of all suites and the tests against the recordings pass.
- [x] 1.8 **[user OK]** Merge step 1. All three steps go in one PR, approved 2027-01-02.

## 2. The LEDs (medium; result: six more LEDs, each with its sources)

- [x] 2.1 SST-20 6500K, SFT-40 and XHP70.3 HI (6 V). Verify: as 1.5; flux at the currents of the datasheet's bin table within
      3 % (4 % at the one point where the SFT-40 datasheet contradicts itself: 0.7 A), voltage within 30 mV of the chart.
- [x] 2.2 SFT-25R and W1, charts read twice, by program and by eye. Verify: both readings within 20 mV and 2 %; otherwise the limits of 2.1.
- [x] 2.3 FFL351A from the test, marked as without datasheet. Verify: the file names no rated current.
- [x] 2.4 XHP70.3 HI: valid, and refused by each of the seven lights with the clear message (D4). Verify: unit test.
- [x] 2.5 Run turbo for every light and LED; check current, light and heat against the LED tests, and note odd results in
      `plant/README.md`, and there that NTG35 is missing and why. Verify: no value leaves a table without the state saying `beyond`.
- [x] 2.6 **[user OK]** Merge step 2. With 1.8.

## 3. Both pages (medium; result: LED selector on the bench page and in the browser)

- [x] 3.1 `cmd/browserdata`: lists per light and LED. Verify: same LEDs as the catalogue; size noted: 74 kB, 7.6 kB with gzip.
- [x] 3.2 Browser session and scenarios take an LED. Verify: `browser/compare.mjs` with another LED for each light,
      `browser/operations.mjs` with a change of the LED.
- [x] 3.3 Selector, sources, marks and hidden recordings on both pages, and in the demo. Verify: page tests at phone and desktop
      width; an LED change in both pages.
- [x] 3.4 CI runs the comparison of 3.2. Verify: run time before and after is noted, at most one minute more. On two cores: 5:09 before, 5:03
      after, so the seven short runs are lost in the noise.
- [x] 3.5 `README.md` and the page's help. Verify: every command in them was run.
- [x] 3.6 After the maintainer tried the page: no "each" with one LED; the maker in front of each LED and the brand in front of each
      light, each written once, in its model file; lists shorten the rest first. Verify: page tests with every light and LED,
      narrow and wide fonts.
- [x] 3.7 Tiers `measured`, `derived`, `estimated` for each light with each LED (D9), in `asil` and on both pages. Verify: unit test
      of every light with every LED; page tests of the lists at every size with both fonts; no trace changes.
- [x] 3.8 **[user OK]** Look at the pages, then merge step 3. With 1.8.
- [ ] 3.9 Trial of the LED choice in iOS Safari, in Firefox and on a real phone. *Not done when this change was archived: open. Tests
      use Chrome only, also with phone sizes and touch events.*

## Workflow follow-up

- Archived in the PR that merges it, after `p14-browser-page`.
- Later changes: LED and driver per channel; more lights; the DA1K, prediction first; NTG35 once there is data; deep red and UV.
