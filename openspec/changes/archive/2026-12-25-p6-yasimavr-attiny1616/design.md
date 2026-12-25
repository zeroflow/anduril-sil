# Design

## Context

The motivation is in proposal.md, the requirements in the spec deltas. The
starting point is the spike (`docs/spikes/yasimavr-x4.md`, commit `339bb7a`).
Checked while planning (2026-12-25, fork `3627788`, yasimavr `4b6c7c5`,
ATtiny1614/16/17 datasheet DS40002204A, instruction set manual DS40002198):

- **yasimavr counts cycles like the older AVR core.** `sim_cpu.cpp` is copied
  from simavr. PUSH, ST and STD take 2 cycles (AVRxt: 1), LDS 2 (3), CALL and
  RCALL 4 (3 and 2), SBI and CBI 2 (1). Storing the program counter at an
  interrupt takes none (2). The spike's 114 cycles for the X4's ADC interrupt
  are this wrong count. By the manual the same code takes 104, plus 2 for the
  program counter and 3 for the `jmp`: **109**.
- **The host's conversion time is wrong.** It uses 15 ADC clocks per sample
  (13 + 2). The datasheet says 13, sampling included: 832 CPU cycles per
  result at 4 samples and 1/16, not 960. The spike measured 11100 results
  per second, 901 cycles, so yasimavr is 8 % slow as well.
- **Interrupt load on the chip, from these numbers:** 109 / 832 = 13.1 %.
- **The rest of the 16 %.** `nice_delay_ms(1)` is 8460 cycles of delay loop,
  0.846 ms at 10 MHz: the host's value. The interrupt load makes it 0.974 ms.
  The spike's 1.00 ms also holds the code around the delay loop, about 2 to
  3 %. The host build will stay faster by that much.
- **Probe of the host correction.** A scratch build with both corrections
  (109 cycles on the X4, 89 on the D3AA) ran both suites:

  | | X4 | D3AA |
  |---|---|---|
  | goldens that no longer match | 7 of 7 | 7 of 7 |
  | value order in golden scenarios | same, except `battcheck-3c`, whose end is cut off by the scenario's end (121 and 117 level changes) | same in all |
  | largest shift outside `battcheck-3c` | 63 ms | 16 ms, in the boot fade |
  | largest shift in `battcheck-3c` | 1.0 s | 0.22 s |
  | invariants, replays, known issues | unchanged | unchanged |

- **The replayed bug was not a frozen colour.** At `847485c`,
  `fsm-standby.c` does not compile for an attiny1616: `SLEEP_MODE_ADC` is
  undeclared with the device pack in use here. The light tried (TS10) has
  other errors at that commit too, but this one is in shared code. The
  runtime failure is the one that the commit message describes for older
  versions: a measurement that needs many sleep ticks because the ADC only
  runs while the CPU is awake.
- **Local prerequisites.** This machine has g++, Python 3.13 and venv, but
  not the libelf headers.

## Goals / Non-Goals

**Goals:**

- The emulator deserves to be the reference: what the X4 firmware uses is
  checked against the datasheet before any result is recorded.
- One scenario set, one manifest, two backends.
- Each change of a host result can be traced to one cause.

**Non-Goals:**

- Charging the host build for other code (EEPROM writes were added by the
  user's decision in D9). PIT and pin interrupts are below
  0.1 % load; the code around delays has no single honest number.
- Making the host build match the emulator by tuning.
- Checking timing against the real light. That needs the light meter.
- A chip description for the avr32dd20 (P7) or yasimavr for the older AVR
  parts (P8). Where a choice is free, take the one that P7 can use.

## Decisions

### D1. Backend names: `host` and `avr`

`avr` means "the real image in an emulator", not the emulator's name. The
build record and reports name yasimavr or simavr. The D4K has only `avr`. If
P8 moves it to yasimavr, no command changes.

`bin/build-fw.sh TARGET --backend avr` writes to
`build/<sha>/<target>@avr/`, next to the host build. Without the option the
path and the result are as today.

- **Default for the X4: `host`.** It keeps every existing command and
  is about ten times faster. The user decides (see Open decisions).
- **Alternative, a second target name:** would need its own light model,
  scenarios and known issues, or aliases everywhere.

### D2. A launcher instead of one self-contained file

yasimavr describes chips in Python and YAML and builds the model through its
Python bindings. The output directory therefore holds `anduril-host`, a small
launcher that starts the Python of the emulator build with `launch.py`,
`libbus.so`, the AVR image and its symbol table. From the outside it is
still one executable path, which is all that supervisor, suite and CLI use.

- **Alternative, generating C++ from the chip description:** gives a real
  single file and saves the start of Python (about 0.3 s, an estimate), but
  is a new generator to maintain for every chip.
- Python runs isolated (`-I`) and only builds the model. The run itself is
  C++, as in the spike.
- `bus.cpp` reads private members of yasimavr by redefining `private`. That
  is safe only because library and client are built from the same pinned
  headers. It stays, in one place, with a comment. Accessors would be more
  patches to carry.

### D3. Build: lock, patches, pinned packages

`yasimavr.lock` names URL and commit, like `simavr.lock`; `YASIMAVR_DIR`
names a checkout. `backend/yasimavr/build.sh` works as the simavr one:

1. AVR image by Anduril's `./make`, with avr-gcc from `PATH` or `AVR_IMAGE`.
   The code for this moves from `backend/simavr/build.sh` to a file both
   source.
2. yasimavr into a venv under `build/yasimavr/<commit>-<key>/`, once. The
   key covers patches, package list, Python version and build script.
   Packages come from PyPI with `--require-hashes`.
3. `bus.cpp` with the fork's bus client, codec and noise generator.

It checks for g++, venv and `libelf.h` first and names the Debian package.
The libelf runtime is present on common systems; only headers are missing.

- **Alternative, the distribution's sip package:** the versions differ
  between this machine (Debian 13) and the runner (Ubuntu 26.04).
- **Alternative, a Docker image:** CI uses none by rule.

### D4. Correct the emulator before recording anything

Order: patches 0001 to 0005 as in the spike, then

- **0006, AVRxt cycles:** the core gets a flag for the newer timing, set in
  the chip descriptions of these families. It covers the instructions in
  the Context and the 2 cycles at interrupt entry. The older chips keep
  their counts, so yasimavr's own tests must still pass.
- **0007, ADC rate, if needed:** task 2.3 first finds where the extra 69
  cycles per result come from. Known so far: each result in free-running
  mode starts with the delay of a manual start (10 cycles).

Each patch gets an AVR test program without Anduril. The tests of the spike
(`count.py`, `regs.py`, `*.c`) become Go tests against programs in
`backend/yasimavr/test/`, like those of simavr.

The spike's client also lacks things that the contract needs: an end for
sleep that nothing can end, a refusal of `--test-no-adc`, and a message that
names the program counter on a crash. They are taken over from
`backend/simavr/main.c`.

### D5. ADC interrupt time in the host build

`host_run_isr()` for the ADC vector adds its cycles, at the current CPU
clock, to a counter. `host_delay()` moves its target by that amount and
goes on. Interrupts delivered outside a delay (sleep, spin, main loop) add
nothing, because the host charges nothing for awake code either.

- **Alternative, advancing time inside the interrupt:** time would then move
  in places that every other rule forbids, and in sleep as well.
- **Alternative, a longer delay by a fixed factor:** wrong whenever the ADC is
  off, and it hides the cause.

**The numbers** are constants in `mcu/<mcu>.c`, counted from the disassembly
with the manual's AVRxt table: 109 for the attiny1616, 89 for the avr32dd20
(avr-gcc 14.3.0, lock commit). A test on the AVR image measures the X4's
number, so a compiler change shows. They are never fitted to a trace.

The same fork change corrects the attiny1616's conversion time to 13 clocks.

**Four commits on `sil-host`, each with its own gate,** so that every
difference has one cause:

| Commit | X4 traces | D3AA traces |
|---|---|---|
| mechanism, both numbers 0 | identical | identical |
| attiny1616: 13 clocks | may change | identical |
| attiny1616: 109 cycles | change | identical |
| avr32dd20: 89 cycles | identical | change |

### D6. How the D3AA results are verified again

No emulator has the avr32dd20 before P7, so nothing independent confirms its
new times. The D3AA goldens are recorded again only if all of this holds:

1. In every golden scenario each channel has the same values in the same
   order as before.
2. Every shift is explained: at most the interrupt load times the length of
   the delays before it, plus one tick of 16 ms.
3. Invariants, both replays and the known issue give the same verdicts.
4. The conversion time of the avr32dd20 is checked against its datasheet.
   The host uses 13 + 2 + SAMPCTRL clocks. While planning the datasheet could
   not be loaded, so this is open. If it is wrong too, its correction is a
   fifth commit with its own comparison.

The load is about 3 % in normal use (89 of 3008 cycles) and about 9 % from
boot until the first temperature measurement, which raises the sampling
time and leaves it raised.

- **Alternative, X4 only and D3AA with P7:** no D3AA golden would change now,
  but the two host models would differ in a known error. See Open decisions.

### D7. Goldens and manifest of the AVR backend

`suite/<target>/suite.toml` gets a table:

```toml
[avr]
golden_tolerance_ms = 5
settle_us = 200
```

Goldens go to `golden-avr/`. The values start at the D4K's; task 5.2 checks
that they fit. Host goldens stay byte-exact. Known issues and replays apply
to both backends without an entry of their own.

### D8. Sleep voltage replay

The new patch makes the condition of `847485c` hold: the measurement takes
longer than the CPU is awake between two starts. It slows the ADC during
sleep measurements only (1/256 clock, longest sample delay and length, ADC
restarted at each measurement) and selects power-down instead of standby.
The first result after a start is thrown away, so two are needed: 12.1 ms.
The firmware starts a measurement every 16 sleep ticks and is awake about
0.4 ms per tick, 6.4 ms in total.

Tried on the host build: the replay passes, and the same patch without the
change of the sleep mode holds the check, so the sleep mode is the cause.
On AVR it is untested; the margin is a factor of about 2.

- Slowing every measurement does not work: at boot the firmware then divides
  by a reading of 0, which ends the host build with SIGFPE.
- The patch replaces `attiny1616-sleep-adc-mode.patch`. The reference says
  that it re-creates the condition and is no revert, and no longer claims
  that `847485c` froze the colour.

### D9. Comparison rule

A pure value comparison would miss the 16 % error, and one fixed time
tolerance fits either clicks or long readouts, not both. The two causes of a
time difference are known:

- **Start phase:** up to one tick of 16 ms, seen as 17 ms in the spike.
  Allowed: 20 ms.
- **Code time that the host does not charge:** grows only while awake, about
  2 to 3 % expected. Allowed: 5 % of the awake time since the last button
  change. Time awake comes from the `sleep` channel.

Plant scenarios compare only state and level: plant values react to
microseconds. In the spike the level sequence matched in 10 of 11 scenarios.

The numbers are fixed here, before the corrected backends have been
compared. If a scenario needs more, the cause is looked for first. Raising a
number or listing a difference is the user's decision.

**After the first comparison** (6 of 12 X4 scenarios failed) the user decided
on 2026-12-25:

1. **The host build charges EEPROM writes.** Found with `aux-config-7c`: the
   save takes 261 ms on the AVR image and took none on the host. The time comes
   from the datasheets (attiny1616: page erase-write 4 ms; avr32dd20: byte erase
   and write 10.07 ms, by the AVR64DD32/28 sheet) and from avr-libc's write
   path, which issues one command per byte and waits for the previous one. The
   mechanism is in both families; the D3AA's one moved golden follows D6, with
   the EEPROM time added to the charged time of rule 2.
2. **`short_us` = 250 for the X4,** instead of 200 for all: the AVR image writes
   direction and level of the aux LEDs up to 215 us apart. It is a number of
   the target's `[compare]` table; suites and other targets keep theirs.
3. **`carry_ms` = 1000.** What runs on over a press keeps its drift, but the
   tolerance started again at 20 ms there. Each button change passes on only
   the tolerance that its own segment had, for 1 s, so a series of clicks does
   not extend it.
4. **Moved clicks in `ramp-stepped` and `lockout-4c`.** Every button change now
   lies mid-tick, and the hold starts after the fade of the button LED has
   ended, because the AVR image is up to 1.6 fade steps behind the host and no
   moment within the fade has the same number of steps on both with a clear
   margin.
5. **`battcheck-3c` is listed as known,** per channel and from 16.3 s on. The
   start time is there so that the readout before the press still counts:
   without it the entry would hide a missing interrupt time.

`asil compare` is a command of its own because `asil check` answers "is the
firmware right" and this one "is the bench right".

### D10. CI

The `sil` matrix gets a `backend` column: D3AA host, X4 host, X4 AVR, D4K.
A `compare` job runs for the X4. The built emulator is cached. A fork commit
must be public before CI can build it. Locally the lock may name an unpushed
commit; `sil-host` is pushed before anduril-sil.

### D11. Upstream drafts

One patch and one short text per fix in `docs/upstream/`: the five of the
spike, 0006, and 0007 if it exists. Each names a small test program and what
it shows before and after. The section says that nothing was posted.

### D12. Phase table

`docs/initial-idea.md` has P6 = breadth and P7 = fuzzer. They become P9 and
P10; P6 to P8 take the plan of 2026-12-25.

## Open decisions for the user

The plan follows the defaults. A different answer changes the tasks named.

| Decision | Default | Changes |
|---|---|---|
| Backend of the X4 without `--backend` | `host` | 3.1 |
| Charge the D3AA now or with P7 | now, under the rules of D6 | 4.4, 4.5 |
| Tolerances of the comparison | 20 ms + 5 % of awake time; extended after the first run, see D9 | 6.1, 6.4 to 6.8 |
| Does a failed comparison fail CI | yes | 7.1 |
| Breadth and fuzzer become P9 and P10 | yes | 7.3 |

## Risks / Trade-offs

- **The replay does not show its bug on AVR,** because the CPU is awake longer
  than estimated → measure the awake time first. If the check holds on the
  patched build, stop and ask. Options: another bug, or this replay on the
  host only.
- **The canary does not show on the X4's AVR image** with corrected timing →
  unlikely, the spike saw it; stop and ask.
- **A comparison scenario exceeds its tolerance** → stop and ask with the
  cause. The likely candidate is `battcheck-3c`.
- **The D3AA rules of D6 fail** → do not update its goldens; stop and ask.
- **Corrected timing breaks a scenario that passed in the spike** (a race like
  the D4K's battery check) → report it as a finding about the firmware, not
  as a reason to undo the patch.
- **yasimavr has more errors that nobody has hit** → group 2 checks each
  peripheral the X4 uses. README says what was checked.
- **Building yasimavr is slow on the runner** → cached; measured in 7.2.
- **A PyPI package disappears** → version and hash are pinned, so the build
  fails instead of changing.
- **Two host targets change their goldens at once** → separate commits per
  target, and a table of old and new times in the commit message.

## Migration Plan

Groups 1 to 3 only add. Group 4 changes host results. Going back means resetting `anduril.lock` and the goldens. Removing
the matrix entry, the `compare` job and `[avr]` disables the new backend.

## Open Questions

- How far both backends are from the real X4. The light meter can answer
  it, for example with the length of a battery readout.
