# Spike findings: host build of Anduril for hank/emisar-d3aa

| | |
|---|---|
| Change | `openspec/changes/spike-host-build-d3aa` |
| Anduril | `~/anduril` @ `71fe301` ("ChangeLog for release"), exported with `git archive` |
| Target | `hank/emisar-d3aa/anduril.h`, MCU `avr32dd20` |
| Host compiler | gcc (Debian 14.2.0-19) 14.2.0, x86_64 Linux |
| Date | 2026-12-17 |
| Reproduce | `spike/host-build/build.sh [ANDURIL_DIR]` |

The proposal does not number the Go/No-Go criteria. The four headings below
map onto the four task groups in `tasks.md` (groups 2 to 5):

1. Device header rewrite and layout proof
2. Unmodified sources compile and link on the host
3. Virtual time: boot to standby and the click scenario
4. Fork cost and time model are acceptable for P1

## Criterion 1: device header rewrite and layout proof

**Verdict: Go.**

Evidence: `tools/rewrite_header.py`, `out/header-report.txt`,
`out/layout_asserts.c` (stage `header` of `build.sh`).

- **Rewrite (D1).** All 40 peripheral instance casts
  `(*(<T> *) 0xNNNN)` in `ioavr32dd20.h` (VPORTA ... SIGROW) now read
  `(*(<T> *)(fake_io + 0xNNNN))`. After the rewrite, `grep` finds no
  instance cast without `fake_io`. The 507 `_SFR_MEM8/16/32(addr)` macros
  stay as they are; the host `<avr/sfr_defs.h>` maps them to
  `fake_io + addr`.
- **Literal addresses not rewritten.** No hex literal in the header that is
  not rewritten is a register access. The script classifies each one:

  | count | class | why it is safe |
  |---:|---|---|
  | 906 | enum values (`*_gc`, `*_gv`) | values, not addresses |
  | 507 | `_SFR_MEMn(addr)` macros | resolved into `fake_io` by host `sfr_defs.h` |
  | 443 | `*_bm`, `*_bp`, `*_gm` | bit masks / positions |
  | 22 | memory map (`*_START`, `*_END`, `*_SIZE`) | Anduril uses only `EEPROM_SIZE` / `PROGMEM_SIZE`, as values; EEPROM addresses in `fsm/eeprom.c` are EEPROM-relative and go through `eeprom_*_byte` |
  | 15 | `FUSE*_DEFAULT`, `LOCKBITS_DEFAULT` | fuse values, only used in the hwdef `FUSES` initializer |
  | 3 | `SLEEP_MODE_*` | `SLPCTRL.SMODE` field values (the DFP header defines them itself) |
  | 3 | `SIGNATURE_0..2` | signature byte values |

- **Layout proof (D2).** `out/layout_asserts.c` has 496
  `_Static_assert(offsetof(T, member) == addr - base && sizeof(member) == n/8)`
  lines, one per struct/SFR pair. Nested paths (`TCA0_SPLIT_LCMP2` ->
  `TCA_t.SPLIT.LCMP2`) and the `_WORDREGISTER` halves (`ADC0_RESL`) are
  included. `gcc -std=gnu99 -fshort-enums -I out/include -I include -c
  out/layout_asserts.c` **passes with no `#pragma pack(1)`**: on x86-64,
  every AVR register struct has the same offsets as on the AVR, because the
  DFP puts every 16/32-bit register at a naturally aligned offset.
  Negative check: changing one expected address
  (`TCA0_SINGLE_CMP1`) makes the build fail on exactly the affected asserts.
- **11 unmatched SFR macros**, all explained:
  - 10 are CPU registers (`CCP`, `SP`, `SPL`, `SPH`, `SREG` and their
    `CPU_*` aliases). They have no instance struct, and Anduril does not
    use them in this build (only `arch/attiny1634.c` writes `CCP`; `_PROTECTED_WRITE` does not write it on the host).
  - `USERROW_USERROW` is the first byte of the array member
    `USERROW_t.USERROW[32]`. The script does not match array members.
    Anduril does not use the user row.

## Criterion 2: unmodified sources compile and link on the host

**Verdict: Go.** `ui/anduril/anduril.c` for `hank/emisar-d3aa` compiles as one
TU with host gcc against the stand-ins in `include/` and the rewritten
device header. The only change to the Anduril tree is the force-included
switch block. The object links against a stub harness.

Evidence: stages `headers`, `build`, `link` of `build.sh`; `out/anduril.i`,
`out/build.log`, `out/build-wide.log`, `out/vectors.txt`.

- **Stand-ins (3.1).** `include/avr/{io,sfr_defs,interrupt,sleep,wdt,eeprom,
  pgmspace,power,xmega}.h`, `include/util/delay_basic.h` and
  `include/host_switch.h` each pass `gcc -fsyntax-only` on their own.
  `util/delay.h` is not needed: D3AA builds with `OWN_DELAY`.
- **Switch block and entry rename (3.2).** `-include host_switch.h`
  predefines `SWITCH_PIN/PORT/ISC_REG/VECT/INTFLG`. The hwdef's
  `#ifndef SWITCH_PIN` block then drops out, and `button_is_pressed()` in
  `out/anduril.i` reads `((host_read_switch() & (1<<4)) == 0)`.
  `-Dmain=anduril_main` renames the entry.
- **Flags (3.3).** Taken from `bin/build.sh`: `-Wall -g -std=gnu99
  -fgnu89-inline -fshort-enums -DCFG_H=... -DMODEL_NUMBER=... -DMCUNAME=...`
  plus the Anduril include dirs. Dropped: `-mmcu`, the DFP `-B/-I`, `-Os`,
  `-mrelax` and `-fwhole-program` (see Deviations). Added:
  `-D__AVR_AVR32DD20__`, `-include host_switch.h`, `-Dmain=anduril_main`.
- **Result with Anduril's flags (`-Wall`): 0 errors, 2 warnings.**
  - `-Wint-to-pointer-cast` x2, at `fsm/eeprom.c:28` and `:43`:
    `(uint8_t *)(EEP_START+1+i)`. An EEPROM-relative integer becomes a
    pointer, and the host `eeprom_*_byte` turns it back into an integer.
    Harmless here.
  - A third warning of the same class came from `fsm/random.c:13`,
    `pgm_read_byte(offset)` with `offset` in `0x0400..0x0FFF`.
    `pseudo_rand()` reads the firmware's own flash as entropy. On the host
    that would dereference address 0x400 and crash. The host
    `pgm_read_byte` now uses `_Generic` to send integer addresses to
    `host_flash_read_byte()`, which reads a fake flash image; pointer
    arguments still dereference normally. No fork hook is needed, but it is
    a surprise worth keeping.
- **Diagnostic pass for host-vs-AVR width issues** (`-Wextra -Wconversion
  -Wcast-align=strict -Wpointer-to-int-cast -Wint-to-pointer-cast ...`,
  `out/build-wide.log`):

  | count | class | reading |
  |---:|---|---|
  | 87 | `-Wconversion` | 46 int->uint8_t, 13 int->int16_t, 10 int->uint16_t, 7 int->int8_t and similar. These are integer promotions that narrow back down. The AVR has the same narrowing, but there `int` is 16 bits, so an intermediate that overflows on the AVR can survive on x86 (e.g. `30 * smooth_steps_speed / diff`, `smooth-steps.c:32`). This is the "int width hides AVR overflows" risk from the design. The warnings do not prove it happens anywhere; they list where to look. |
  | 65 | `-Wcast-align` | 60 from the rewritten instance casts `(T *)(fake_io + base)` and 5 from `_MMIO_WORD/DWORD`. All of them are aligned at run time: `fake_io` is `aligned(64)`, every instance base is aligned for its widest member, and the D2 asserts pin the member offsets. UBSan alignment checks run in criterion 3. |
  | 18 | `-Wsign-conversion` | the same promotion story |
  | 8 | `-Wunused-parameter` | state callbacks that ignore `arg` |
  | 2 | `-Wint-to-pointer-cast` | the EEPROM sites above |

  `-Wpointer-to-int-cast` reports nothing: no pointer is stored in an
  integer.
- **Struct layout outside the register file.** `Config` (the EEPROM
  image, `EEPROM_BYTES = sizeof(Config)`) holds a `uint16_t
  channel_modes_enabled`. On x86 that field sits at offset 18 and
  `sizeof(Config)` is 66. With AVR packing (`-fpack-struct=1`) it sits at
  17 and the size is 65. The spike starts from an empty EEPROM, so this
  does not matter here. It matters in P1 as soon as an EEPROM image is
  exchanged with real hardware or with an avr-gcc build.
- **Link (3.4).** `harness/stub.c` provides `fake_io`, `_delay_loop_1/2`,
  `host_sleep_cpu`, `host_read_switch`, `host_cli/sei`, `host_wdt_reset`,
  `host_eeprom_read/write` and `host_flash_read_byte`, plus an empty
  `main`. The link succeeds, and `nm out/stub-link` shows
  `T __vector_6` (RTC_PIT = `WDT_vect`), `T __vector_8` (PORTA_PORT =
  `SWITCH_VECT`) and `T __vector_26` (ADC0_RESRDY = `ADC_vect`). These
  match the device header's `*_vect_num`.

## Criterion 3: virtual time, boot to standby and the click scenario

**Verdict: Go.** The unmodified firmware (plus the two hooks below) boots,
runs the weak-battery test, drops into power-down standby, turns on at
level 50 on a click and goes back to off and standby on a second click. All
of it runs in deterministic virtual time, under ASan/UBSan with no report.
The 20 s scenario takes about 25 ms of wall time.

Evidence: stages `harness` and `scenario` of `build.sh`; `harness/`,
`out/d3aa-trace.txt`, `out/d3aa-trace-passes{1,16}.txt`,
`out/d3aa-trace-no-adc.txt`, `out/d3aa-trace-early-click.txt`.

### 4.1 Time model (`harness/harness.c`, unit check `harness/unit_time.c`)

- Sim time is a `uint64_t` in units of 1/7.68 GHz. This divides every CPU
  clock the part can run (FRQSEL 1 to 24 MHz, PDIV 2 to 64) and the
  32.768 kHz RTC exactly.
- `_delay_loop_2(n)` advances 4n CLK_PER cycles. CLK_PER comes from
  `CLKCTRL.OSCHFCTRLA` (FRQSEL, 4 MHz at reset, 12 MHz after
  `mcu_clock_speed()`) divided by `CLKCTRL.MCLKCTRLB`, so
  `USE_DYNAMIC_UNDERCLOCKING` is honoured. The trace shows it switching
  between PDIV 4X and 1X.
- The PIT period is `2^(PERIOD+1)` RTC cycles from `RTC.PITCTRLA` and
  restarts on every change.
- The ADC starts on `ADC0.COMMAND.STCONV` while enabled. It completes after
  `accum * (SAMPCTRL+2+13)` ADC clocks and keeps converting while FREERUN
  is set. It stops in power-down, and in standby unless RUNSTBY. AIN25
  reads `Vbat * 100/430` against `VREF.ADC0REF`. TEMPSENSE inverts
  `mcu_temp_raw2cooked()` with the prefilled `SIGROW.TEMPSENSE0/1`
  (1024 / 2048, set to 25 C).
- PCINT is raised by a scripted switch edge according to the ISC of
  `PORTA.PIN4CTRL`.
- ISRs are delivered only at time points, in vector order, while I is
  set. `cli` holds them pending.
- Unit check results: 1000 ms of `_delay_loop_2` at 12 MHz is exactly
  1000.000 ms and delivers **64** PIT ticks. PDIV 2X halves the count for
  the same time. With I clear nothing is delivered, and one pending tick
  arrives after `sei`. CYC4096 gives 8 ticks/s. The ADC reads 3.729 V
  through the D3AA divider formula, with a free-running period of 80 us.
  A press edge wakes power-down at the scripted time.
- **Resolved: 64 ticks, not 62 or 63.** Task 4.1 first expected 62 or 63
  ticks, which assumes a 16 ms tick, as in the `fsm/wdt.c` comment "every
  16ms (62.5 fps)", inherited from the attiny85 WDT. On avr32dd20 the tick
  is the RTC PIT at CYC512 of 32.768 kHz = 15.625 ms = 64 Hz, and
  `arch/avr32dd20.c:237` says the same. The model follows the register, as
  the task asks ("WDT period from `RTC.PITCTRLA`"). The maintainer chose
  to change the expected value in tasks.md to 64 (2026-12-17), and 4.1 is
  done.

### 4.2 Hangs, spin points and hooks

| site | what happens without a hook | handled by |
|---|---|---|
| `fsm/standby.c:27` `while (button_is_pressed()) {}` | spins without a time point | **no fork change.** `SWITCH_PORT` = `host_read_switch()` (D5 option 1); more than 3 reads without a time point count as a spin and jump to the next event |
| `hw/hank/emisar-d3aa/hwdef.c:220` `while (! irq_adc) {}` | **boot hangs** (verified: unpatched build, exit 3 "wall-clock limit hit") | **fork hook `HOST_SPIN()`**. `irq_adc` is a plain volatile global with no preprocessor route: `#define irq_adc` would also rewrite its definition and every ISR write |
| `fsm/main.c:59-88` awake main loop | no time point if `loop()` neither delays nor idles | **fork hook `HOST_IDLE()`** after `loop()`. It jumps to the next event after N passes with no new interrupt (`HOST_PASSES_PER_EVENT`, default 1). In this scenario it never had to jump |
| `RTC.PITSTATUS`, `CLKCTRL.MCLKSTATUS` spins (`arch/avr32dd20.c`) | exit at once (mock reads 0) | nothing |

- Both hooks live in `patches/*.patch`, applied to the scratch export
  `out/src`, never to `~/anduril`. `fsm/main.h` gets no-op defaults. A
  patched build without `host_hooks.h` has no reference to
  `host_spin/host_idle`, so AVR builds are unchanged.
- Hang detection: (a) a wall-clock limit that re-arms at every time point
  (`HOST_WALL_LIMIT`, default 60 s) catches spins with no time point,
  exit 3. (b) The harness exits with 4 if 10 s of sim time pass without a
  main-loop pass or a non-idle sleep. Verified with `HOST_NO_ADC=1`: the
  hooked spin keeps jumping to PIT ticks and the run stops at 10015.625 ms
  with exit 4 (`out/d3aa-trace-no-adc.txt`). Scripted inputs do not count
  as progress.
- A software reset (`RSTCTRL.SWRR`) ends the run with exit 5.

### 4.3 D7 scenario (`harness/scenario_d3aa.c`, `out/d3aa-trace.txt`)

Battery 3.7 V, 25 C, EEPROM erased, switch released. Clicks (100 ms
press) at 8000 and 10000 ms, end at 20000 ms. The trace is printed at
time points: one line per change of DAC0.DATA, VREF.DAC0REF, PORTA/D
DIR/OUT, aux PINnCTRL, TCA0 split PWM, MCLKCTRLB, PITCTRLA and ADC0.CTRLA,
plus switch edges and standby entry/exit.

| check | result |
|---|---|
| boot blink | PASS. BST (PA6) high at 50.6 ms, DAC ramps level 1 to 74 under weak-battery load test (peak dac10 = 1023 at 2.5 V Vref), off at 69.4 ms; no extra blinks (strong Li-ion) |
| standby after boot | PASS. Power-down sleep at 4625.2 ms, after the post-off voltage display on the aux LEDs (USE_SMOOTH_POVD), 80 PIT wake-ups in standby |
| 1st click -> level 50 | PASS. Smooth steps reach `DAC0.DATA = 0x0A00` (PWM1[49] = 40 << 6, Vref 1.024 V) at 8357.7 ms, HDR (PD5) = 1, BST (PA6) = 1 |
| 2nd click -> off | PASS. `DAC0.DATA = 0`, HDR = 0, BST = 0 (DAC 0 at 10646.0 ms after the smooth ramp-down) |
| standby again | PASS. Power-down sleep at 15218.9 ms |
| sanitizers | ASan + UBSan (`-fno-sanitize-recover=all`) on firmware and harness: no report |

Run stats: PIT 822, PORTA 1, ADC 18705 ISRs; 18073 idle sleeps, 66
power-down, 128 standby (sleep LVP measurements); 76 `HOST_SPIN` calls
(the weak-battery test); 0 `HOST_IDLE` jumps; 0 PORT/VPORT alias conflicts.

**Finding (Anduril behaviour, not the harness): a click before the first
standby runs thermal regulation on a garbage temperature.** With the
first click at 3000 ms (`HOST_PRESS1_MS=3000 HOST_DEBUG=1`,
`out/d3aa-trace-early-click.txt`), level 50 is reached and then steps
down (49, 48, 46, ...) because `temperature` reads 213 C. Cause:
`adc_reset` starts at 2 and is decremented on every deferred ADC pass, so
it reaches 0 about 1 s after boot. During that time
`smooth_povd_state` forces voltage mode on every tick
(`ui/anduril/smooth-povd.c:62-64`), so the temperature handler never runs
with `adc_reset > 0`. `adc_smooth[1]` therefore starts from 0 and creeps
up by 1 per sample. Leaving standby sets `adc_reset = 2`
(`fsm/standby.c:81`), which hides the problem in the normal flow. The
mechanism is all in firmware logic; the harness only sets the rates. Worth
confirming on a real D3AA: insert the battery, then click within about 4 s.

### 4.4 Main-loop passes per event

- Code reading of the `loop()` branches the scenario reaches:
  `steady_state` runs `smooth_steps_iter()` when an animation is in
  progress, then always `idle_mode()`. `off_state` and `smooth_povd_state`
  take the final `else` branch, which is `idle_mode()`.
  `smooth_steps_iter()` paces itself with `nice_delay_ms(10)` or
  `nice_delay_ms(1 + 30*speed/diff)` per step, i.e. by time, not by pass.
  `strobe_state_iter`, battcheck, beacon and SOS (not reached here) also
  pace by `nice_delay_ms`. No reached path counts passes.
- Re-run with `HOST_PASSES_PER_EVENT=1` and `=16`: the traces, check
  results and the EEPROM dump are byte-identical
  (`out/d3aa-trace-passes{1,16}.txt`). This was expected: with
  `USE_IDLE_MODE` every awake pass ends in `sleep_cpu()`, so `HOST_IDLE`
  never jumps (0 jumps). The pass count only matters for a UI that builds
  without `USE_IDLE_MODE` or a state branch that neither sleeps nor
  delays.

## Criterion 4: fork cost and time model are acceptable for P1

**Verdict: Go.** The fork needs two small hooks. The one-pass-per-event
model is not even exercised for this target, because idle mode already
gives the main loop a natural time point.

### Required fork hooks

| # | file:line (71fe301) | change | proposed macro |
|---|---|---|---|
| 1 | `hw/hank/emisar-d3aa/hwdef.c:220` | `while (! irq_adc) {}` -> `while (! irq_adc) { HOST_SPIN(); }` | `HOST_SPIN()`, no-op default in `fsm/main.h` |
| 2 | `fsm/main.c:85` (after `loop();`) | add `HOST_IDLE();` | `HOST_IDLE()`, no-op default in `fsm/main.h` |
| (defaults) | `fsm/main.h` (end) | `#ifndef HOST_SPIN / HOST_IDLE ... #define ...() #endif` | n/a |

Other hwdefs with the same `quick_volt_measurement()` pattern need hook 1
too (same `USE_WEAK_BATTERY_PROTECTION` code). A shared helper in `fsm/`
would turn it into one site; P1 should grep for `while (! irq_` across
`hw/`.

Not hooks, but host header work: the switch block (`host_switch.h`,
because the hwdef guards with `#ifndef SWITCH_PIN`) and `pgm_read_byte`
on an integer address (`fsm/random.c:13`).

### Deviations from design.md

- **Pinned source export.** The `~/anduril` working tree is on branch
  `fix-aux-voltage-hysteresis` (HEAD `048f504`, one commit past
  `71fe301`, with an untracked `openspec/`). `build.sh` exports `71fe301`
  with `git archive` into `out/src` instead of reading the working tree,
  and copies the gitignored DFP header from the working tree. `git status`
  of `~/anduril` was identical before and after (the untracked
  `openspec/` was already there).
- **Time unit** 1/7.68 GHz instead of "CPU cycles at 12 MHz" (D3), so that
  the 4 MHz reset clock, all prescalers and the 32.768 kHz PIT are exact.
- **Tick is 15.625 ms (64 Hz), not 16 ms** (D3 text and task 4.1). See
  4.1.
- **Switch read (D5 option 1).** `host_read_switch()` jumps to the next
  event only after more than 3 reads without a time point, not on every
  read. Jumping on every read would move time inside `WDT_inner()`, which
  reads the switch once per tick, and would coalesce ticks.
- **`HOST_IDLE` semantics**: jump after N passes *without a new interrupt*.
  A pass that follows a delivered ISR never jumps, so a tick is always
  handled before the next one arrives.
- **Flags.** `-fwhole-program` is dropped, because the harness needs the
  ISRs and the renamed entry as external symbols (not tried with
  `__attribute__((used))`, design open question 2). Also dropped: `-Os`
  and the AVR-only `-mmcu`, `-mrelax` and DFP `-B/-I`. Added: `-D__AVR_AVR32DD20__`.
- **Extra stand-in behaviour** beyond D6: `pgm_read_byte` dispatches on
  argument type (fake flash for integers); `<stddef.h>` comes in through
  `eeprom.h` / `pgmspace.h`, as with avr-libc (Anduril relies on `NULL`
  from there).
- **Port model.** PORTx/VPORTx aliasing and the SET/CLR/TGL strobes are
  emulated at time points (see the risk below).

### Recommendations for P1

1. **Header strategy: keep the rewrite.** The D1 rewrite plus D2 asserts
   work unchanged for a DFP header: 40 instances, 496 proven pairs, no
   `pack(1)`. Generate per MCU family at build time; the asserts make
   any layout surprise a compile error.
2. **Write side effects need an access hook.** A memory-backed mock
   cannot see individual writes. Several `OUTSET/OUTCLR/DIRSET/DIRCLR`
   writes between two time points collapse into the last one, and
   `mcu_set_auxrgb_power()` does exactly that for R, G and B. The same
   goes for write-1-to-clear flags, `CCP` and `STCONV`. It did not affect
   the D7 checks (main LED pins use plain `PORTx_OUT`; 0 alias
   conflicts), but aux LED and button LED behaviour is not trustworthy
   yet. Candidate for P1: compile the firmware TU with
   `-fsanitize=thread --param tsan-distinguish-volatile=1` and a custom
   `__tsan_volatile_write*` runtime. That gives a per-write callback
   without touching sources. Alternatives are page protection with a
   SIGSEGV handler, or fork hooks in `arch/*.c`.
3. **Time model: keep "time moves only at explicit points"** with
   `_delay_loop_2`, `sleep_cpu`, `HOST_SPIN` and `HOST_IDLE`. With
   `USE_IDLE_MODE` the main loop already sleeps on every pass, so "one
   pass per event" is a safety net, not the normal path. Model the PIT
   from the register (64 Hz on this part), not from the comment.
4. **Hook list for the fork:** `HOST_SPIN()` in ISR-flag spins (1 site
   for D3AA, more across `hw/`), `HOST_IDLE()` in `fsm/main.c`, with
   no-op defaults in `fsm/main.h`. Nothing else was needed for D3AA.
5. **Struct layout outside the register file.** `Config` is 66 bytes on
   x86 vs 65 with AVR packing (`channel_modes_enabled` at offset 18 vs
   17). Before EEPROM images are exchanged with hardware, choose between
   `-fpack-struct=1` for the firmware TU (check every libc struct
   crossing the boundary) and packing `Config` in the fork.
6. **int width.** 87 `-Wconversion` sites mark where 16-bit `int`
   overflow on the AVR could behave differently on x86. Not measured
   here. Candidates for an AVR-leg comparison (simavr or hardware) in P1.
7. **ADC low-pass at boot.** Report the early-click thermal finding
   upstream (or check it on hardware first): it is the kind of bug the
   bench is meant to find.
