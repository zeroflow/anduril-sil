# The real D4v2: identify, back up, measure, flash

The light, as described on 2026-12-29 (nothing read out yet): FET+1 driver,
LEDs Luminus SST-20 4500 K 70 CRI (four, by the model), cell Sony/Murata US18650VTC6.
Expected is a 0113. Other drivers are **not** covered here and must not get a 0113, for
example a D4v2 with a boost driver or a D1 with a linear driver.

In this order. Parts 1 to 3 do not change the light. The implementation moves this
page to `docs/hardware-checks/d4v2.md` and adds the bench's predictions.

## 1. Identify the driver (needed, before anything else)

Note every line. If two of them contradict each other, stop.

| # | What | FET+1 (this change) | Something else |
|---|---|---|---|
| 1 | Order or invoice: driver and LEDs | "FET+1"; an older light | "linear", "Linear + FET", "boost", "Lume X1", "dual channel", "tint ramp" |
| 2 | Version check: light off, 15 clicks | 0-1-1-3 (or 0114, 0115), then the date. 0 is a very short blink | 02xx: linear, boost or Lume X1. 0135, 0136, 0215: two channels. No model number: old firmware, use lines 3 to 5 |
| 3 | Unscrew the head, cell out, photograph the driver | six pads, four and two; few parts on the spring side; often a red board | three pads: UPDI, so an avr32dd20. Several parts on the spring side: linear. The colour alone proves nothing (ToyKeeper) |
| 4 | Chip signature, read with the adapter | `1E 94 12` (attiny1634) | no answer over ISP: bad contact, or another chip |
| 5 | Version text in the backup of part 2 | `0113.` and a date | another number |

The version says what is **installed**, which is right for the driver only if nobody
flashed the wrong target before. So line 2 and line 3 must agree.

Never choose the target by the name "D4v2". Which target the two-channel, the older
boost and the Lume X1 variants need is **unconfirmed**. For these the number read out in
line 2 is the only safe answer; without one, ask the seller.

## 2. Back up (needed)

You need a USBasp and the Hank/Emisar pogo adapter with 4+2 pins. **Cell out.** The
USBasp supplies the driver. The programming lines of this chip do not drive the LEDs
(unlike those of the D4S), but do not look into the light.

Either the browser flasher (`anduril-webflasher`, USBasp support is experimental): it
saves flash, EEPROM, fuses and lock bits, and shows the model. Or avrdude 7 or newer:

```sh
avrdude -c usbasp -p t1634 -n                       # contact and signature only
avrdude -c usbasp -p t1634 -U lock:r:-:h -U lfuse:r:-:h -U hfuse:r:-:h -U efuse:r:-:h
avrdude -c usbasp -p t1634 -U flash:r:d4v2-flash.hex:i -U eeprom:r:d4v2-eeprom.hex:i
avrdude -c usbasp -p t1634 -U flash:r:d4v2-flash-2.hex:i   # again: both must be equal
```

- **Lock bits:** the last two bits decide. `11` (0xFF): readable. `10`: readable, but
  only a chip erase allows writing. `00`: reading is blocked, and what comes back is
  not the firmware. Then there is **no backup, and erasing is final**: stop and decide.
- Anduril's flash scripts set no lock bits. Whether the factory does is **unconfirmed**.
- Keep the files outside the repo. The EEPROM holds the settings and the calibration
  of the temperature sensor.

## 3. Measure with the firmware that is on the light

Equipment: the logger `luxmeter-s3.yaml` (TSL2561 and MLX90614), the setup of
`x4-stellar.md` (ceiling bounce, dark room, black tape on the head, tail stand, still
air), a multimeter, a DC clamp meter for 20 A or more, scales.

Use the US18650VTC6, and note its age and, if a charger shows it, its resistance. **Stop turbo at
70 °C on the head, or if it has not become darker after 30 s.** The light can burn
skin and set things on fire at close range.

**Needed**

1. Weigh the light without and with the cell. Check that there are four LEDs.
2. Settings: note the thermal limit and any changed ramp; do not reset the light.
3. Voltage: resting cell with the multimeter, then the battery check (3C). Once with a
   full cell, once at about 3.6 V. Checks the 0.17 V of the model.
4. Temperature: after an hour at rest, the light's own temperature readout and the
   room temperature.
5. Tail current with the clamp meter: at the top of the regulated range (level 75: the
   fourth of seven steps in the stepped ramp; expected 0.35 A), at the top step (level
   130), and 1 s into turbo. Expected 17 A, by
   calculation up to 20 A. Turbo for 3 s at most, full cell. Do not use the current
   range of a multimeter: its leads limit the current.
6. Ramp steps in one recording: up, down, up, down, 3 to 4 s per step (`luxlog.py log`,
   then `levels`).
7. Turbo with light and head temperature until the light has levelled out, from rest and
   with a full cell. This recording is used for the fit.
8. The same again after full cooling and recharging. This one only checks the fit.

**Nice to have**

9. A third turbo run, from about 3.7 V. With the current 1 s into turbo it gives the
   resistance for a better FET model.
10. One step that the firmware does not reduce, for 11 minutes: loss of light with
    temperature.
11. Aux colours in lockout at five cell voltages; button LED off, low and high.
12. Standby current with aux off and low.

If the light is hot or the cell below 4.1 V before run 7 or 8, the run does not count.

## 4. Flash (only after the user's decision)

Conditions: the lines of part 1 agree, the two backups are equal, and the hex file has
the **same model number** as the light.

```sh
avrdude -c usbasp -p t1634 -e -U flash:w:anduril.m0113.r2026-12-11.hank-emisar-d4v2.hex
```

The file name is the one of release r2026-12-11. Do not write fuses, and do not run `flash-tiny1634-fuses.sh`.

- The erase also deletes the settings, unless the EESAVE fuse is set. Afterwards, at room
  temperature, do a factory reset (13 clicks and hold, or hold the button while tightening
  the tailcap): it calibrates the sensor.
- An error while writing usually means that a pin slipped. Do not put the cell in; write
  again.
- Back to the old state: `-e -U flash:w:d4v2-flash.hex:i -U eeprom:w:d4v2-eeprom.hex:i`.
- **Risks:** a wrong target (design, D3); a slipped pin; loss of the settings. Forum users
  report two D4v2 that stayed dead after flashing; the cause was not found.

After flashing: version check, one click, ramp to the top, then turbo for 3 s with the
clamp meter. Compare with step 5. Then repeat step 7 once.

**What is lost without flashing:** nothing for current, voltage and cooling. With an older
build the step levels and step-down times may not match the bench (design, D8).

## Sources

- Fork: `MODELS`, `hw/hank/emisar-d4v2`, `noctigon-kr4`, `emisar-2ch`, `lume-x1`, `bin/flash-*.sh`, `docs/which-hex-file.md`
- Datasheet ATtiny1634 (Atmel-8303H): lock bits table 22-2, signature, EESAVE, ADC table 19-4, timer 1 section 12.8.4
- Drivers sold: <https://intl-outdoor.com/products/emisar-d4v2-high-power-led-flashlight>
- Driver and target: <https://budgetlightforum.com/t/emisar-d4v2-flash-kit-instructions-official-how-to/57807> (pages 1, 12, 14), <https://ivanthinking.net/2021/12/10/emisar-d4v2-anduril-2-hex-file-selection-for-flashing-firmware/> (board colour and spring side)
- Backup command: <https://anduril.click/guides/hanks.html>
- Currents, lumens, weight: <https://1lumen.com/review/emisar-d4v2/>
- `anduril-webflasher`: `docs/hardware-log.md`, `hardware.html` (photos of both pad layouts)
