# Tasks

Each group records its outcome in `spike/host-build/FINDINGS.md` as it
finishes (criterion, Go/No-Go, evidence, any required fork hook with file and
line). Nothing is written to `~/anduril`.

## 1. Scaffold

- [x] 1.1 Create `spike/host-build/` with a `build.sh` that takes the Anduril path (default `~/anduril`), records its commit, and runs the steps below into `spike/host-build/out/`; verify `./build.sh` runs, prints the commit (`71fe301`), and leaves `~/anduril` with a clean `git status`
- [x] 1.2 Start `FINDINGS.md` with the four Go/No-Go criteria from proposal.md as headings, the Anduril commit, gcc version and date; verify the file exists with all four headings

## 2. Device header rewrite and layout proof (criterion 1)

- [x] 2.1 Write the rewrite script (design D1) that copies `arch/dfp/avrdd/include/avr/ioavr32dd20.h` to `out/` with every `(*(<T> *) 0xNNNN)` pointed into `fake_io`, and lists any literal address it did not rewrite; verify the list of unrewritten addresses is empty or each entry is explained in FINDINGS.md
- [x] 2.2 Extend the script to emit `out/layout_asserts.c` (design D2) with one `_Static_assert(offsetof(...))` per matched struct/SFR pair, plus a list of unmatched SFR names; verify `gcc -std=gnu99 -fshort-enums -c out/layout_asserts.c` succeeds, and record the pair count, unmatched count and pass/fail in FINDINGS.md (apply the `#pragma pack(1)` fallback and re-run only if an assert fails)

## 3. Host avr-libc stand-ins and full build (criterion 2)

- [x] 3.1 Write host headers under `spike/host-build/include/` for `avr/io.h` (includes the rewritten device header), `avr/sfr_defs.h`, `avr/interrupt.h` (`ISR` -> `__vector_N`, `cli`/`sei`, design D4), `avr/sleep.h`, `avr/wdt.h`, `avr/eeprom.h`, `avr/pgmspace.h`, `avr/power.h`, `avr/xmega.h` (`_PROTECTED_WRITE`), `util/delay_basic.h` (`_delay_loop_2` as a call into the harness), per design D6; verify each header compiles alone with `gcc -fsyntax-only`
- [x] 3.2 Add the predefined switch block (design D5 option 1) and the `-Dmain=anduril_main` entry rename to the build; verify the preprocessed `ui/anduril/anduril.c` for `-DCFG_H=hank/emisar-d3aa/anduril.h` uses `host_read_switch()` in `button_is_pressed()` (check `out/anduril.i`)
- [x] 3.3 Compile `ui/anduril/anduril.c` as a single TU with the Anduril flags from `bin/build.sh` (minus `-mmcu`, DFP and `-Os` AVR-specifics) plus `-I spike/host-build/include`, iterating on stubs until it compiles; verify the object builds with zero errors and record every warning class (especially int-width and pointer-size related) in FINDINGS.md
- [x] 3.4 Link against a stub harness that provides `fake_io`, `_delay_loop_2`, `sleep_cpu`, `host_read_switch` and an empty `main`; verify the link succeeds and `nm` shows `__vector_N` for the RTC PIT, ADC0 RESRDY and PORTA PORT vectors, then mark criterion 2 Go/No-Go in FINDINGS.md

## 4. Virtual time and boot-to-standby (criterion 3)

- [x] 4.1 Implement the harness time model (design D3): cycle clock, prescaler from `CLKCTRL.MCLKCTRLB`, WDT period from `RTC.PITCTRLA`, ADC completion after `ADC0.COMMAND` start with the result from a fixed battery voltage (~3.7 V on AIN25), PCINT from scripted switch edges, ISR delivery only while interrupts are enabled; verify with a harness-only unit check that 1000 ms of `_delay_loop_2` calls at the boot prescaler deliver 64 WDT ticks (RTC PIT CYC512 at 32.768 kHz = 15.625 ms; the 16 ms / 62.5 Hz figure in `fsm/wdt.c` comes from the attiny85 WDT)
- [x] 4.2 Handle the remaining spin `hw/hank/emisar-d3aa/hwdef.c:220` and the awake main loop per design D5 (option 3 on a scratch copy if no preprocessor route exists); add a harness timeout of 10 s sim time without progress; verify boot no longer hangs and record each site that needed a patch as a required fork hook in FINDINGS.md
- [x] 4.3 Prefill `SIGROW.TEMPSENSE0/1`, run the D7 scenario under `-fsanitize=address,undefined` and print the register trace; verify the trace shows the boot blink, standby (power-down sleep), the default level on click (HDR pin PD5 high, BST enable PA6 high, `DAC0.DATA` nonzero), and off plus standby on the second click, with no sanitizer report; save the trace as `out/d3aa-trace.txt` and mark criterion 3 in FINDINGS.md
- [x] 4.4 Check whether any `loop()` path in `ui/anduril/anduril.c` reached by the scenario depends on the number of main-loop passes per tick (e.g. `smooth_steps_iter`, `strobe_state_iter`, idle mode); verify by reading those paths and by re-running the scenario with 1 vs 16 passes per event, and record whether the traces differ in FINDINGS.md

## 5. Verdict (criterion 4)

- [x] 5.1 Complete FINDINGS.md: Go/No-Go per criterion with evidence links, the final list of fork hooks (file, line, proposed macro), deviations from design.md, and recommendations for the P1 design (header strategy, time model, hook list); verify every criterion has a verdict and every patched site from 4.2 appears in the hook list

## Workflow follow-up

- Review FINDINGS.md with the maintainer before planning P1.
- Archive the change once the findings are accepted; `spike/` can be deleted after P1 lands.
