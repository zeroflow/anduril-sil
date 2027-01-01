# Design

## Context

See proposal.md for the reason. Marks: **measured** (with throwaway code while planning, not in the branch),
**read** (in the code or a named source), **estimate**.

The plant is `internal/plant/physics.go` and the stepping half of `plant.go`. Its callers are the supervisor's
driver and the scenario driver; the invariants and the web page's recorder use the pure function from registers to
current.

## Measurements

### Does C++ reproduce the Go numbers?

The complete physics was ported, same operations in the same order, and both were fed the same register changes:

- 12 random streams of 600 s, every light with every cell it takes, 720,000 plant ticks;
- the register changes of all 18 plant scenarios of the suites, 379,300 ticks.

Each tick compares 14 state and operating values bit by bit, and the 9 rounded values that leave the plant.

| C++ plant | ticks with a different bit | with a different rounded value |
|---|---|---|
| gcc 14 `-O2`, glibc `exp` | 3,770 of 720,000; 819 of 379,300 | 0 |
| gcc 14 `-O2`, **own `exp`** | **0; 0** | 0 |
| Emscripten 7.0.5 `-O3`, **own `exp`**, in Node | **0; 0** | 0 |
| gcc 14 `-O3 -march=native`, fused multiply-add allowed | 712,570 of 720,000 (an earlier set of random streams) | 0 |

The largest relative difference in the first row is 6e-15. Causes:

- **`exp`** is the only library function that differs. `sqrt` and rounding are exact by definition; `log` and `pow`
  are not used. Go has its own `exp` in assembly for x86-64. Emscripten's `exp` gave the same bits as glibc's.
- **Fused multiply-add.** Go's `exp` uses it if the CPU has it. With it switched off, **Go itself** differs from Go
  in 649 of 720,000 ticks (one light, no rounded value). The compiler uses it only when told to.

### With the real bench

`asil` with the C++ plant through cgo, against the unchanged `asil`:

| | |
|---|---|
| Suites of all seven lights, D3AA and X4 Stellar also as AVR image | 9 of 9 pass; **106 of 106 traces byte-identical**, 18 of them with the plant |
| Go unit tests | pass |
| e2e tests of plant, control loop and real-light recordings | pass, in 3 of 3 runs, after one fault of the trial was fixed (D1) |
| Goldens that change | **0**. None of them contains the plant, so they could only change through the firmware's inputs |
| Time for the nine suites, five at a time | 269 s instead of 263 s |
| One plant step: D3AA, D4K, D4v2, D1 in turbo | 0.4, 0.5, 3.0, 38 us; Go 0.4, 0.6, 3.1, 30 us. The trial solved each step three times, Go twice |
| First build of `asil` | 2.4 s instead of 1.0 s |

Not run with the C++ plant: the other e2e tests and `asil compare`. Task 1.8 and 1.9 do.

### The chips without Python

The spike's generator, changed in about 20 lines, was built into a native program with the bench's bus and run by
`asil` with up to seven scenarios per chip: attiny1634 (D4v2), attiny85 (D4S), avr32dd20 (D3AA), attiny1616 (X4).
**27 of 27 traces are byte-identical.** As WebAssembly only the attiny1634 has been run.

### Speed

Turbo in `asil` natively: D1 10x, X4 Stellar 10x, 0273 18x, D4v2 20x, D3AA 22x, D4K 23x, D4S 26x. The D1, which
the spike measured in the browser, is one of the two slowest, so the 11x on a phone should be near the lower end
(**estimate**: the ratio between lights may differ in WebAssembly).

## Decisions

### D1: The plant runs inside `asil`, through cgo

Decided by the owner on 2027-01-01: building `asil` may need a C++ compiler.

| | cgo, in `asil` | in the emulator process |
|---|---|---|
| Programs to change | one | three: yasimavr (C++), simavr (C), the host build (C, in the Anduril fork, with its own pin) |
| Protocol | none | cell, room temperature, sensor error, state out and in, debug values |
| Power cut, open tailcap, cell swap, reset | the plant goes on while no firmware runs, as today | that process is gone: heat and charge would have to be carried over by `asil`, or a plant run there as well |
| Real time, pause, speed | unchanged, the call is made on the driver's goroutine | the plant's tick moves into all three run loops |
| A crash in the plant | ends the supervisor; the firmware ends with it, as today when a supervisor is killed | ends the firmware; `asil` reports it |
| Speed | as Go, above | saves one exchange per 10 ms; not needed |
| `go test` without a compiler | 14 packages need the plant and do not build | builds, but the plant tests need an emulator |

The crash is the one point for the other side, and it is a real one: the throwaway plant kept its model reader in a
global variable, and e2e tests that start plants in parallel crashed (**measured**; with a lock they pass). So: no
global state in the C++ code, a test that creates and steps many plants in parallel, and the tests run under the address and
undefined-behaviour sanitizers. The code is small and gets only numbers that Go has checked.

Go frees the C++ object when its `Plant` is no longer used, and must keep it alive during every call.

A plant as WebAssembly inside Go would need no compiler, but a checked-in binary or Emscripten for every developer,
and a new dependency. Not measured, not chosen.

**Without a compiler** the build must say so: a file for `!cgo` stops it with a name that reads as the reason. There
is no second implementation in Go to fall back to; that would be the copy this change removes. CI needs nothing
new: README asks for gcc 14, and the emulator build for g++.

### D2: Own `exp`

About 20 lines: Go's x86-64 algorithm (public domain SLEEF, by way of Go's source, whose notice comes along) with
`std::fma`, which is exact on every machine, by hardware or in software. This is what makes the results equal to
today's, and equal in every browser.

Compiler guards instead of flags: cgo refuses `-ffp-contract=off` (**measured**), so the source stops the build if
fused multiply-add or fast math is switched on for it (`__FP_FAST_FMA`, `__FAST_MATH__`). Plain x86-64 and
WebAssembly have neither.

The other way, the C library's `exp`, would also have kept every trace here. It was not chosen because then nothing
promises it for the next light.

### D3: The sources live in `internal/plant/`

The Go tool notices changes of C++ files only inside the package's directory. The browser build includes them from
there. libstdc++ is linked in statically, so that `asil` still needs only the C library (**measured**).

### D4: Models are parsed in Go only and handed over as numbers

Go reads and checks the TOML files as today, and writes a resolved model as a flat, versioned list of numbers, plus
the channel names that the register numbers stand for. cgo gets that list, and so does the browser: a Go command
writes it for every light and cell into one data file at build time.

So there is no TOML or JSON reader in C++ or JavaScript, no second check, and the browser's model is `asil`'s by
construction. Light and cell are separate lists, because a cell is swapped at run time. Unlike in the spike, nothing
is compiled in: one module serves every light with its chip.

Reading TOML in the browser would only help somebody who wants to edit a model there. Nobody asked for that.

### D5: Old numbers are kept as a file, not as code

Before the Go physics go, they write check files: per light the list of numbers, register changes, and the exact
state at intervals. They hold their own model, so a later fit does not touch them. The C++ plant must reproduce them
natively and in Node. Tests that call inner functions of the physics move to the same inputs through the C++
interface; no expected value changes.

### D6: The browser core

- **One module per chip**, because registers and outputs are compile-time tables in `bus.cpp`. The board line is a
  run-time text: the macro names a variable.
- `bus.cpp` gets one seam: image and symbols can come from memory instead of files. Its run loop is used as it is.
- The chip description is generated from yasimavr's own, by its Python, at build time.
- The Node runner reads scenario files and writes the same trace format as `asil run`, in the same order of plant
  step, events and grants.
- The image is the one of `anduril.lock`, with its symbols, so that level, state name and readings are compared too.

### D7: The comparison is for equality, not for a tolerance

Decided by the owner on 2027-01-01: exact for every light, no tolerance and no list of known deviations.

Every suite scenario of every light; reference is `asil run` with yasimavr. All evidence so far is exact equality, and
a tolerance would hide the first small error. If a light differs and the cause is not a mistake, stop and ask.

What it does not cover: the page's worker, and anything the emulator itself gets wrong.

### D8: A CI job of its own

`browser` needs the job `yasimavr`, and no other job needs `browser`. So a broken Emscripten cannot hold up a
firmware change, but a pull request shows the failure. The Emscripten image is pinned by digest. Decided by the owner
on 2027-01-01.

### D9: If step 1 fails

If a check changes and the cause cannot be removed: keep both plants, and let the job `browser` compare them for
every light with the files of D5. Step 2 then goes on with the C++ plant in the core only.

## Risks

- **The newer chips as WebAssembly.** Shown natively only when this was planned. Settled in step 2: all four chips are
  exact (see "What step 2 showed").
- **Duration of the CI job.** Not measured. If it is long, split it by light as the other jobs are.
- **A new Go or C library changes `exp`:** no longer matters after step 1.
- **Another processor architecture.** The bench is for x86-64; the guards of D2 stop a build that would differ.
- **One plant, one mistake.** A wrong formula is then wrong in both places, and the comparison cannot see it. Only
  the recordings of real lights can, as today.

## What step 2 showed

All measured with Node 22 on the development machine.

- **82 of 82 traces byte-identical** to `asil run`: every suite scenario of the seven lights, on all four chips. The 30
  check files of the plant are equal to the last bit in WebAssembly as well. Nothing had to be tuned for it.
- **Size** (with gzip): attiny1634 363 KB (143), attiny85 358 KB (142), avr32dd20 373 KB (146), attiny1616 438 KB
  (169). One module serves five of the seven lights. The module with the plant built in was not larger than the spike's.
- **Speed in the long turbo scenario**, eight scenarios at a time: D1 16x, D3AA 17x, X4 13x, 0273 25x, D4S 25x, D4v2
  27x, D4K 27x. The slowest stretches are ramps on the X4, at 9x. The spike's 11x on a phone was for the D1, so the
  X4 may be somewhat slower there (**estimate**).
- **Two lights stay dark without symbols**: D4K and 0273, whose plant reads the level from a variable. Step 3 must
  let the plant read their PWM registers, as described below, before an own file can light them.
- `asil check` plays more than the scenario file: it appends button actions until the light is off. Only `asil run` plays
  exactly the file, so that is the reference.
- A worker per scenario, because a boot uses up its module instance. A page needs the same for every reset.

## The way to the page

Sizes are relative. Every step can be merged alone.

| Step | The user gets | Checks | Size |
|---|---|---|---|
| **This change, 1:** one plant | the same results on every CPU, one place for the physics | check files, suites, recordings | medium |
| **This change, 2:** browser core | proof that browser and `asil` agree, for seven lights | traces equal in CI | medium |
| **Next, 3:** the page, served locally | all seven lights in the browser, with the newest official firmware or an own `.hex` | browser tests, short-press test | large |
| **Next, 4:** settings and backups | the light keeps its settings; the flasher's backup runs as it was on the light | browser tests | small |
| **Last, 5:** releases, level and mode | choice of release, level and UI mode as in `asil up --web` | image equals the published one | medium |
| **Last, 6:** publishing | a link | licence and address check | small |

After step 3 the page can already be used; 4 to 6 are independent of each other, except that 6 without 5 has only
one firmware per light.

### What step 3 must include

**What stays double.** The worker of the page has to do in JavaScript what the supervisor does in Go: pace, speed,
pause, press sequences, the list of clicks, tailcap, cell swap, reset with EEPROM and heat carried over. The spike's
worker has 310 lines for all of it. Cheap to share: the data of the page (catalog, aux pins, channels, UI mode
address) come from Go at build time through D4's command, and the current per channel from the C++ plant. Sharing the
rest would mean moving the supervisor to C++, which the owner decided against. Instead, one button script runs
through the worker and through `asil`, and clicks and trace must agree.

**A press keeps its length.** In the spike, a press right after loading was listed as `1C` at 00:00:00.0, and once
the light did not turn on. Loading and the speed measurement each run as one block, so press and release wait and
are then handled at the same sim time (**read**). Such a press never turned the light on in 40 tries at different
moments (**measured**). Required: press and release carry the time at which they happened; the worker applies them that far
apart in sim time, times the speed; and long work is done in slices. Test: press for 100 ms of wall time while the
worker measures; the click list shows about 100 ms, and the light turns on.

**Phone layout.** Sub-values sit too close above the next heading, and "aux magenta high, LED high" is squeezed. The
style sheet is that of `ui/web`, so the fix also helps `asil up --web`. Test: screenshot at phone width.

**Own files.** Anduril's version string in the image gives the model number, and that the light. Another known model:
offer to change the light. No or an unknown number: ask which light. Another chip's image is refused.

**Two lights without symbols.** The D4K and the 0273 dither their PWM, and the plant reads the intended level from a
variable of the firmware. An own `.hex` has no symbols. The plant can read the PWM registers instead: on the D4K, turbo
and its heat were the same (1965.1 and 1965.5 lm after 58 s), and at a medium level the value moves by 4 % around the mean
(**measured**). The page should show a mean over some ticks.

**What is shown for own files:** light, heat, cell, aux and sleep as always. Level, state name and the firmware's own
readings: unknown. UI mode: unknown, unless the settings layout of that build is known.

### What steps 4 to 6 rest on

- **Level and mode.** Both need addresses that move from build to build: by one byte between the last two
  releases. The web flasher already builds every release in a container, to get the settings layouts. Built that way, the
  seven lights of r2026-12-11 and r2026-10-26 are **14 of 14 byte-identical** to the published files, so the symbols
  are right for them. Cost: four addresses and 19 to 24 state names per build, read from a file the flasher already
  has; about 1 KB each (**estimate**), for seven builds per release. The place for it is the flasher's catalogue, which
  needs a change in that repository. The address of the UI mode is there already.
- **Cross-origin.** GitHub's release downloads send no CORS header; the flasher's site sends `*` (**measured**). So the
  page can read hex files from the flasher's catalogue, wherever it is hosted, and needs no copies.
- **Settings** go into the browser's storage, one EEPROM per light. Project pages of one GitHub account share their
  storage, so the names need a prefix. A button erases them.
- **Backups.** The flasher's ZIP holds flash and EEPROM, so a light can run as it was saved. It also holds the chip's
  serial number, which the page must neither show nor store. Everything stays in the browser.
- **Licences.** anduril-sil is GPL-3.0-or-later. yasimavr declares GPLv3 and Apache-2.0, its sources say "version 3 or
  later", and both go together with version 3. The flasher's code is MIT and can be used. The site must name the exact
  commit of its source, with lock and patches, and carry the licence texts; each release's firmware needs the link to its source, which
  the flasher's manifest has.

### Phone and other browsers

On a 2025 mid-range Android phone in Chrome: starts, fits the screen, 11x in turbo and 3581x asleep; holding and releasing by
touch ramps up and down and stops on release (**measured**). Open: Safari on iOS, Firefox, heat and battery over a long
run. Smallest test: the page of step 3 on an iPhone and in Firefox, a click, a hold and the speed display; and 30
minutes of turbo at speed 1 on a phone, with battery level before and after.
