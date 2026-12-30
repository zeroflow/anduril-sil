# Hardware check: boost driver 0273

For a real light that reports model 0273, with four LEDs. Nothing here flashes or resets
the light. Bench numbers are from the planning trial and rest on estimates (design, D4);
they will be replaced by those of the final model.

"3C" is three clicks. "10H" is nine clicks and a hold. "Off" means the main light is off.

## Safety

- Turbo can burn skin and set things on fire at close range. Never look into the light,
  and never cover it.
- Tail stand on something that does not burn, still air. Stay next to it.
- **Stop (1C) at 70 °C on the head, or if turbo is still above 90 % of its start after
  2 minutes.** The bench falls below 90 % after 10 to 50 s, depending on the host.
- Stop also if the cell tube gets too hot to hold, or at any smell, flicker or noise. Then
  take the cell out.

## Needed

Setup as in `x4-stellar.md`: logger with light and head temperature, ceiling bounce, dark
room, black tape on the head. Do not move anything between or during recordings.
Full cell means at least 4.1 V at rest; note its type and age.

**1. Version, before anything else.** Off, **15C**. It blinks 0-2-7-3 (0 is a very short
blink), buzzes, then the date. Expected: 2026-12-11. Works in both UIs.

- Another model number: stop. This page does not fit.
- Date from 2025-07-07 to 2026-12-11: go on, no flashing. Another date: stop and ask.

**2. Settings, without changing them.**

| What | How | Meaning |
|---|---|---|
| UI | off, **3C**, and **2C** while it still blinks the voltage | temperature readout: Advanced UI. Nothing: Simple UI. In the Simple UI do not click 2C after the readout has ended: that turns on level 130 |
| Ramp style | off, hold until the top | visible steps, or smooth |
| Ceiling | then 1C (off), 2C from off | as bright as the top of the ramp: ceiling as expected |
| Thermal limit | cannot be read | note whether anybody ever changed it. Do not open the menu |

**3. Advanced UI, if step 2 says Simple UI:** off, **10H** once. This changes a setting;
**10C** from off puts it back at the end. Turbo does not exist in the Simple UI.

**4. Weight** with and without the cell. Are there domes on the LEDs?

**5. Voltage:** resting full cell with the multimeter, then **3C**. Note both.

**6. Temperature:** after at least an hour at rest: off, **3C**, then **2C** while it
blinks. Note the readout and the room temperature. 1C ends it.

**7. Steps**, one recording, full cell, light cold:

1. Off, **1C**. If the ramp is smooth: **3C** while on. Then 1C (off).
2. Start the recording. Hold from off until it lights: step 1. Wait 3 to 4 s.
3. Six times: hold about half a second until it changes once, release, wait 3 to 4 s.
4. Six times down: click, then hold about half a second (2H); wait 3 to 4 s.
5. **2C** while on: turbo. After 3 s 1C.
6. If you changed the ramp style: 1C, 3C, 1C puts it back.

**8. Ceiling**, light at room temperature, full cell: start the recording, then **2C from
off**. That is level 130, **not turbo**. 10 minutes, then 1C.

**9. Turbo run 1**, at room temperature after at least an hour, full cell. Start the
recording with the shortest interval, wait 10 s, then **1C, wait 2 s, 2C**. 10 minutes,
then 1C. Used for the fit.

**10. Turbo run 2**, the same again after full cooling and recharging. **Not used for the
fit**, only to check it. Hand it over separately.

A run does not count if the light was warm or the cell below 4.1 V at its start. If the
first 2C did not make it brighter than step 8, it was not turbo: see step 3.

## Optional

- Turbo from a cell at about 3.6 V: does the light start as bright as with a full cell?
  A boost driver should; this checks the input side.
- Low cell, about 3.0 V, level 1C only: does it light at all?
- Aux colour in lockout (4C, and 4C again) at a few cell voltages.
- Clamp meter in turbo. Only a rough check: a wire in place of the tailcap adds contacts.
  Nothing in the model depends on it.

## Prediction of the start model

Frozen before any recording was looked at. 25 °C, full cell, thermal limit 45 °C, Advanced UI,
a light of 75 g without the cell. Scenarios: `dm11b-steps.json`, `dm11b-ceiling.json`,
`dm11b-turbo.json`; all values with ranges: `data/dm11b-*-prediction.csv`. Light in percent
of the value 1 s after the level was reached. The ranges come from changing one estimate at a
time: current 1.8 to 2.2 A, efficiency 0.85 to 0.93, five heat values.

| Steps | 1 | 2 | 3 | 4 | 5 | 6 | 7 | turbo |
|---|---|---|---|---|---|---|---|---|
| Level | 10 | 30 | 50 | 70 | 90 | 110 | 130 | 150 |
| Light, % of turbo | 0.03 | 0.44 | 2.0 | 6.5 | 16 | 34 | 61 | 100 |
| LED current, mA | 0.6 | 6.7 | 31 | 99 | 252 | 555 | 1,100 | 2,000 |

| Turbo after | 5 s | 10 s | 15 s | 20 s | 30 s | 1 min | 2 min | 3 min | 5 min |
|---|---|---|---|---|---|---|---|---|---|
| Light, % | 99 | 96 | 86 | 78 | 58 | 53 | 44 | 40 | 32 |
| range | 99 | 88-98 | 71-96 | 60-90 | 56-70 | 50-57 | 40-48 | 33-43 | 28-35 |
| Head, C | 30 | 33 | 37 | 39 | 42 | 46 | 49 | 50 | 50 |
| Light, sensor reads 5 C low | 99 | 98 | 93 | 84 | 74 | 58 | 51 | 47 | 37 |
| Light, sensor reads 5 C high | 99 | 93 | 77 | 65 | 56 | 47 | 37 | 31 | 23 |

| Ceiling (level 130) after | 10 s | 30 s | 1 min | 2 min | 3 min | 5 min |
|---|---|---|---|---|---|---|
| Light, % | 99 | 97 | 93 | 78 | 68 | 54 |
| range | 99 | 95-98 | 88-95 | 71-86 | 58-73 | 47-61 |
| Head, C | 29 | 36 | 42 | 48 | 49 | 50 |

The sensor's error is not known before the readout of step 6. The readout then picks the
row; that is not a fit. The bench itself shows 28 °C at 25 °C.
