# Handoff: spike-host-build-d3aa (state on 2026-12-17)

Read this file to resume work after a context reset. The full evidence is
in `FINDINGS.md`.

## Status

- OpenSpec change `spike-host-build-d3aa`: 13/13 tasks done, archived on
  2026-12-17 to `openspec/changes/archive/2026-12-17-spike-host-build-d3aa/`.
- `./build.sh` runs end to end from a clean `out/` (exit 0). All four
  criteria in FINDINGS.md: **Go**.
- `~/anduril` was not touched. The build exports `71fe301` with
  `git archive`, because the working tree is on branch
  `fix-aux-voltage-hysteresis` (`048f504`). The tree also had an untracked
  `openspec/` before the spike started.

## Task 4.1 decision (settled)

Task 4.1 first expected 62 or 63 WDT ticks per second (a 16 ms tick, from
the attiny85-era `fsm/wdt.c` comment). The avr32dd20 tick is the RTC PIT
at CYC512 of 32.768 kHz = 15.625 ms = 64 Hz. The maintainer chose to
change the expected value in tasks.md to 64; the unit check asserts 64
and passes.

## Key findings

1. **Possible Anduril bug: a click before the first standby triggers a
   thermal step-down.**
   - What happens: the first click comes within about 4 s of battery
     insert, during the post-off voltage display. The light reaches level
     50, then `temperature` reads about 213 C and the level steps down
     (49, 48, 46, ...).
   - Cause: `adc_reset` starts at 2 and reaches 0 about 1 s after boot.
     During that time `smooth_povd_state` forces the ADC into voltage mode
     on every tick (`ui/anduril/smooth-povd.c:62-64`), so the temperature
     handler never runs while `adc_reset > 0`. `adc_smooth[1]` therefore
     starts at 0 and creeps up by 1 per sample.
   - Why it is usually hidden: leaving standby sets `adc_reset = 2`
     (`fsm/standby.c:81`).
   - Reproduce: `HOST_PRESS1_MS=3000 HOST_DEBUG=1 out/d3aa` (also saved as
     `out/d3aa-trace-early-click.txt`).
   - Next step: confirm on real D3AA hardware.
2. **Fork hooks needed (only these two):**
   - `HOST_SPIN()` at `hw/hank/emisar-d3aa/hwdef.c:220`, the spin
     `while (! irq_adc) {}`. Without it, boot hangs (verified).
   - `HOST_IDLE()` after `loop()` in `fsm/main.c:85`.
   - Both get no-op defaults in `fsm/main.h`. The patches are in
     `patches/`.
3. **Write side effects are invisible to the memory mock.** Several
   `OUTSET/OUTCLR/DIRSET/DIRCLR` writes between two time points collapse
   into the last one, and the same holds for write-1-to-clear flags.
   `mcu_set_auxrgb_power()` is affected, so aux and button-LED behaviour is
   not trustworthy yet. P1 candidate: build the firmware with
   `-fsanitize=thread --param tsan-distinguish-volatile=1` and a custom
   `__tsan_volatile_write*` runtime, which gives a callback on every write.
4. **`Config` (the EEPROM image) differs in size**: 66 bytes on x86, 65 on
   the AVR (`channel_modes_enabled` at offset 18 vs 17). This matters when
   EEPROM images are exchanged with hardware.
5. **`pseudo_rand()` reads its own flash as entropy** (`fsm/random.c:13`,
   `pgm_read_byte` on the integers 0x400..0xFFF). The host `pgm_read_byte`
   handles this with `_Generic`, sending integer addresses to a fake flash
   image.
6. **The header rewrite and layout proof work** for this DFP: 40
   instances, 496 asserted pairs, no `pack(1)` needed.

## Next steps

1. Have the maintainer review FINDINGS.md before P1 planning.
