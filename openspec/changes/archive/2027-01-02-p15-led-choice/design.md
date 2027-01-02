# Design

## Context

See proposal.md for the why. What the code does today:

- A light file names one LED model and its wiring; `internal/plant` turns light and LED into one list of numbers for
  the C++ physics, which both `asil` and the browser core use. The list holds one LED.
- An LED file holds current, voltage, flux, `lm_per_w` and optionally `flux_drop_per_k`. In the files in use the flux
  already contains the loss in optic and glass of one light. Beyond the last point the tables go on in a straight line.
- The browser page gets those lists ready-made from `cmd/browserdata`.
- Goldens hold scenarios without a plant, so no LED can change them. Plant scenarios and the tests against the
  recordings do depend on the LED.

## Goals / Non-Goals

**Goals:** another LED gives a plausible light with known sources; a light with its own LED stays bit-identical.

**Non-Goals:** colour, beam and throw; LED ageing or failure; a claim of accuracy for a combination nobody measured.

## Decided

By the maintainer, 2027-01-02:

- The four measured lights keep their curves (D8).
- NTG35 is left out now and researched later; the docs say so (D7).
- The XHP70.3 HI gets its LED file, but no light gets a board for it. It comes with the DA1K, which has it (D4, D9).
- Another LED restarts the light: cold, with cell, charge and settings kept (D5).

Approved with the plan: a current above the rating is allowed and marked (D5); both 519A files stay and show as one entry (D8); W1 is
CSLNM1.TG (D7); LEDs per channel are in the format now, in the physics later (D6); tiers came in while building (D9).

## Decisions

### D1 LED files say what they are

New keys; the loader stays strict.

| Key | Meaning |
|---|---|
| `maker`, `type`, `variant` | shown in this order; several files can share a type (`519A`). Lists show maker and type. The maker is nowhere else |
| `house_brand` | `maker` only sells the LED under its own brand: real maker and datasheet unknown |
| `voltage_v` | nominal voltage class of one LED: 3, 6 or 12 |
| `flux_at` | `led` = bare LED, `front` = already out of the light |
| `rated_a` | highest continuous current in the datasheet; absent without a datasheet |
| `rated_from` | document of `rated_a`, when no source is a datasheet |
| `only_for` | lights whose fitted values this file belongs to; absent = for all |
| `[[sources]]` | `kind` (`datasheet`, `test`, `recording`, `estimate`), `document`, `revision`, `url`, `date`, `from_a`, `to_a`, `conditions`, `bin`, `destroyed` |

How far datasheet and tests reach (`datasheet_to_a`, `tested_to_a` in the catalogue) follows from the sources, which
must cover the table without a gap; so it cannot contradict them.

The five files in use become `flux_at = "front"` with `only_for`. Their tables do not change by a digit.

Alternative: datasheet and test as two files, joined at load. Rejected: the joint needs a decision per LED (scale of
the upper part), which belongs in data that can be read and reviewed.

### D2 LED tables are computed once, from raw points

Datasheets give values at a junction temperature of 85 C (Luminus, Cree LED) or 25 C (Nichia, ams OSRAM). The model wants
them for a head at 25 C. `cmd/ledtable` reads `plant/leds/raw/<id>.toml` (points as read, temperature coefficients,
thermal resistance, bin) and writes the LED file: Tj = 25 C + Rth x heat, solved per point. A test runs it again and
compares. Reading errors of the charts are noted in the raw file.

- Voltage: the datasheet's typical value. Flux: the typical value or a middle bin, named in the source. SFT-40 and SFT-25R charts
  show only the change of the voltage, so their absolute voltage rests on one typical value.
- Above `datasheet_to_a`: the test's *shape*, joined at the last datasheet point (voltage by a constant offset, flux by a
  factor). One sample must not shift the datasheet part.
- PDFs are not committed; the source holds document number, revision and URL.

### D3 What of a light holds with another LED

| Value | With another LED |
|---|---|
| wiring, registers, sense ratios, regulator and boost limits | kept: they belong to the driver |
| `r_ohm`, `r_tube_ohm` | kept: wire, FET, spring |
| heat capacities and conductances, sensor delay | kept, but less certain: fitted together with the own LED's heat |
| boost efficiency | kept; depends a little on the string voltage |
| `max_a` of a 7135 or linear channel | kept |
| `max_a` of the D4S FET channel | kept, but it is an estimate for its stand-in LED: the current will not follow the LED |
| optic loss | new light value `optic`, applied to LED files with `flux_at = "led"` only |
| `output_factor` | **dropped** (1): it corrects the own LED's file and bin |
| `lumens_basis` | replaced by a text made from the LED's sources |
| recordings, sensor error of the real light | sensor error still offered; recordings are not, they show the other LED |

`optic` covers optic, glass and bezel. Today's files use 0.85 for the optic alone and note that about 0.80 is right with glass and
bezel, so lights get 0.80, marked as an estimate, unless they have a better source.
Go multiplies the flux by it before the numbers go to C++. Light lost in the optic stays in the head as heat, as today.
With the own LED no multiplication takes place at all: not even a factor of 1.

### D4 Which LED fits

- A light's `[led]` gets `voltage_v` (default 3): what one position of its board takes. An LED of that class fits; count and
  wiring stay. The string voltage is `series` x `voltage_v`.
- No light gets a second board for another class. A 6 V LED in place of 2S2P would be electrically possible in the Stellar X4, but
  is not sold.
- Anything else fails before a firmware starts, with `led_incompatible`, for example: "XHP70.3 HI is a 6 V LED; the
  Emisar D1 (linear) feeds 3 V LEDs straight from one cell." The catalogue lists only what fits.
- The size of the package is not checked: the files have no source for what fits under an optic.
- Fitted files of other lights are refused too, and a general file is hidden where the own LED has the same `type`.

So the XHP70.3 HI (6 V) is offered by no light yet. Its file is read, checked and tested like the others, and every present light
refuses it with the message above. A light that takes it will have `voltage_v = 6`, or 12 with a second LED file:
the datasheet knows both wirings, and which one the DA1K has is not known.

### D5 Changing the LED means a new start

`--led` at `asil up`, `plant.led` in scenarios. In a running instance `asil light [TARGET] --led ID` uses the existing change of light:
firmware starts anew, cold, EEPROM kept. For the same target, cell, charge, ambient temperature, sensor error, speed and
pause stay; a failed start brings the former LED back. Changing the target gives that light's own LED.

Alternative: swap while running, like a cell. Rejected: nobody swaps an LED in a hot light, and the C++ would need a new call.

Over the rated current: allowed, as in real FET lights, but the state says so: `led.range` is `datasheet`, `tested` or
`beyond`, and `led.over_rated` is true while the largest current per LED is above `rated_a`. Both are derived from values that exist already and
are not part of the trace.

### D6 Channels

Single-channel and multi-channel lights, and mixed drivers, exist: the D4K has three linear channels, the Noctigon M44 a
linear and a boost channel. Format, with what is built:

```toml
[[channels]]
name = "flood"
driver = "boost-pwm"                                  # later; today one driver per light
led = { model = "...", series = 2, parallel = 2 }     # later; today [led] for all channels
```

| Now | Later, with the first light that needs it |
|---|---|
| one LED type for all channels; `--led ID` changes all of them | `--led CHANNEL=ID` |
| state and catalogue hold `leds` as a **list**, each with its `channels`; one entry today | more entries, same API |
| per-channel keys fail as unknown keys | LED and driver per channel; LED list and driver per channel in the C++ (new list version) |

Building the physics now would change the C++ and its check files for no light on the bench.

### D7 LEDs of the first set

Datasheet and test for each. "To" is the highest current covered.

| LED | Datasheet | Conditions, to, rated | Test above it |
|---|---|---|---|
| SST-20 6500K | Luminus PDS-002946 Rev 12 | Tj 85 C, to 3 A, 3 A (surge 4) | maukka 2018, t/52520, to 6.8 A, not destroyed |
| 519A | Nichia NVSW519A STS-DA1-6102D | Tj 25 C, to 2.4 A, 2.2 A (pulse 2.4) | koef3 2024, t/223258, peak 1524 lm at 7.6 A |
| SFT-25R | Luminus PDS-003372 Rev 02 | Tj 85 C, to 7.5 A, 5 A (7.5 at Tj <= 130 C) | koef3 2024, t/225143, pre-production sample, peak at 8.2 A |
| W1 | ams OSRAM KW CSLNM1.TG v1.8, 2025-07-25 | Tj 25 C, to 3.3 A, 3 A | koef3 2023, t/72144, peak 1032 lm at 5.6 A |
| XHP70.3 HI, 6 V | Cree LED CLD-DS266 Rev 11A | Tj 85 C, to 7.2 A, 7.2 A | koef3 2024, t/223546, 4000K, peak 8730 lm at 19.8 A, undamaged |
| SFT-40 6500K | Luminus PDS-003134 Rev 05 (discontinued) | Tj 85 C, to 8 A, 8 A (surge 10) | koef3 2023, t/220791, peak 3208 lm at 14.2 A; djozz 2021, t/67043, to 20 A, erratic above 11 A, phosphor damaged |
| FFL351A | **none known** | shop: 2.88 V, 3 A | koef3 2024, t/224065, 3700K, to 9.2 A, peak 1385 lm at 8.4 A |

`t/N` is the topic number on budgetlightforum.com. Datasheet URLs:

- `https://download.luminus.com/datasheets/` + `Luminus_SST-20-WxS_Datasheet.pdf`,
  `Luminus_SFT-25R-WES-A_3535_Datasheet.pdf`, `Luminus_SFT-40-WxS_Datasheet.pdf`
- `https://led-ld.nichia.co.jp/api/data/spec/led/NVSW519AT-E(6102D)R70%20R8000%20R9080.pdf`
- `https://look.ams-osram.com/m/57ff2d5cec104d4e/original/KW-CSLNM1-TG.pdf`
- `https://downloads.cree-led.com/files/ds/x/XLamp-XHP70.3.pdf`

Gaps:

- **NTG35**: a house brand of the shop of Emisar and Noctigon; who makes the LED was not found. No datasheet, and no
  test of voltage or light. Only colour data at four currents is published. Left out rather than guessed from a similar LED.
- **CSLNMT.TG**: no document, product page or test found. W1 means CSLNM1.TG here.
- **FFL351A**: a house brand of FireFlies, real maker unknown; the file says so, and INFO too. It says "no datasheet"; `rated_a` is absent, the shop's 3 A is in the source text.

### D8 The curves of the measured lights stay

Datasheet curve, brought to a head at 25 C and x 0.85, against the curve in use, at the currents the light uses. For the FFL351A
koef3's test takes the datasheet's place.

| Light, LED | A per LED | Voltage | Light | Light, relative to the top |
|---|---|---|---|---|
| D4v2 FET+1, SST-20 | 1.5 / 3 / 3.6 | -6 / +11 / +11 mV | +1.3 / +0.1 / +0.1 % | within 1.2 % |
| D1, SFT-40 | 1.5 / 3 / 5 / 6.87 | +15 / +80 / +145 / +186 mV | +10 to +13 % | -2.3 to 0 % |
| D4v2 (boost), 519A | 0.5 / 1 / 1.4 / 2 | +29 / +36 / +39 / +49 mV | +3 to +4 % | -1 to 0 % |
| Stellar X4, FFL351A | 0.7 / 1.5 / 2 / 2.75 | -73 / -102 / -139 / -206 mV | +18 to +22 % | -3.4 to 0 % |

The light columns compare the LED files without the light's `output_factor` (D4v2 0.92, D1 1.08, X4 1.20): most of the
X4's 20 % and much of the D1's 10 % is what that factor already corrects.

The datasheet ends at 3 A for the SST-20; 3.6 A is the test's shape. What a swap would do in the turbo scenarios, everything else unchanged
(rms: simulation against recording, light in points of percent, head in C):

| Light | Current | Light, lm | Head peak | rms light | rms head | Tests |
|---|---|---|---|---|---|---|
| D4v2 FET+1 | 14.41 -> 14.28 A | 3965 -> 3945 | 52.5 -> 51.4 C | 1.3 -> 1.7 | 1.5 -> 1.4 | fail at some points |
| D4v2 (boost) | LED 2.00 A, cell 6.73 -> 6.84 A | 2095 -> 2184 | 58.6 -> 58.6 C | 1.3 -> 2.2 | 1.3 -> 1.3 | fail at some points |
| D1 | 6.87 A | 1907 -> 2152 | 48.4 -> 56.6 C | 3.6 -> 16.5 | 1.9 -> 4.3 | fail clearly |
| Stellar X4 | LED 5.5 A, cell 10.30 -> 9.66 A | 2484 -> 3042 | 56.3 -> 56.3 C | up to 15.7 off, limit 7 | not computed | fail clearly |

The factors were left in, so the lumens after a swap count that correction twice. Without them, as D3 has it, the D1 would give
about 1990 lm and the X4 about 2540 lm. Percent, current and heat do not depend on it.

- D4v2 FET+1: the datasheet confirms the curve. D4v2 (boost): close.
- D1: only the voltage matters. A linear driver burns cell minus LED voltage, and 0.19 V less there heats the sensor later, so
  the step-down comes late. Two independent tests measured 3.47 V at 8 A, about 0.2 V below the datasheet's typical LED, so
  the curve in use is nearer to real samples. A swap would need a new fit of the heat values.
- X4: its curve was fitted together with its driver; the test's sample is
  0.2 V lower at 2.75 A. Its light agrees with the curve in use times 1.20.

**No curve is swapped.** That would need the maintainer's OK per light, and a new fit.

**519A twice.** `nichia-519a` (datasheet) serves D3AA, D4K and D4S, `nichia-519a-sm503` (test) the measured D4v2 (boost). Using the
second for all changes no golden; `asil check` of D3AA and D4K stays without failures; one unit test fails (it expects a file
without flux drop). Light rises 2 % (D3AA 953 to 975 lm, D4K 2052 to 2096 lm), head peaks move by 0.2 C or less. The
other way round worsens the D4v2 (boost) as above. Merging gains nothing visible: `type = "519A"` shows it once per
light. Both stay as fitted files, and a third, general one serves the other lights.

### D9 Tiers, and the DA1K as their test

Built here after the maintainer tried the pages. The words are `measured`, `derived` and `estimated`, in files, JSON and on the pages.
A light file has `tier` for the light with its own LED, and `tier_source`, its report, when it is measured. The driver kind cannot
give it: D3AA and X4 share one, but only the X4's driver was measured. One function, `Light.TierWith`, gives the tier with an LED: another
LED makes a measured light derived, the others stay. The catalogue carries the result and its sentence, so no page knows the rule.

The tier stands behind the name in the lists. On a handheld that is too long for the closed list, so it has a second line there.
The list of lights shows the running light with the LED it has now. The keys for the sensor error are IDEAL and REAL, because "MEASURED"
would read as a tier.

DA1K: Anduril model 0281 (`hw/hank/lume-x1`, avr32dd20), one XHP70.3 HI 5000K, wired for 6 or 12 V
(not known; the firmware is the same for 6, 9 and 12 V). Against the measured X4 (0461,
`hw/fireflies/lume-x1/attiny1616`):

| | X4 | DA1K | For the model |
|---|---|---|---|
| Boost design, three current paths, highest active path decides | same | same | take over |
| DAC | 8 bit, 0.55 and 2.5 V | 10 bit (`<< 6`), 1.024 and 2.5 V | from the source |
| Enable; paths 3, 2, 1 | PB3; PB4, PB5, PA7 | PC1; PA5, PA6, PA7 | from the source |
| Ratio of paths 3:2 | 88.9 fitted | about 89 from the ramp (level 50 to 51) | take over |
| Ratio of paths 2:1 | 122.9 fitted | about 125 from the ramp (level 5 to 6) | take over |
| DAC voltage at the top level | 2.49 V, 5.5 A | 2.09 V (856 of 1024) | absolute current is an estimate |
| Efficiency, input limit, undervoltage | fitted or estimated | other LED, one string | estimate |
| Heat, sensor delay, optic | fitted | other host | estimate |

The top current is the best question for the measurement. With the X4's scale it is 4.6 A, if the LED is wired for 6 V. The 32 W version
0282 uses 716 instead of 856; if its name means LED power, 0281 gives about 38 W, or 6 A at 6 V. The designer of the driver gives a
nominal input of at most 40 W, and 5.5 A at 6 V or 2.75 A at 12 V as a conservative output (budgetlightforum.com/t/65319, first post,
2021, about the first version of the driver). The wiring has to be found out first; the prediction is written down before the light
is measured.

## Risks / Trade-offs

- [A FET light is only as good as the LED's voltage] On a full cell the D4v2 takes 14.5 A with its SST-20 and 17.6 A with the 519A
  (test data), but 15.9 A if the 519A datasheet is simply extended. -> The tested part is required for FET lights, and its source is shown.
- [LEDs beyond their limits] That D4v2 drives a 519A with 4.4 A, rated 2.2; the D1 would push 6.9 A through a W1 that was
  tested to about 5.6 A. Real LEDs may die there. -> Mark in state and page; the bench does not simulate damage.
- [Samples differ] About 0.2 V between datasheet and samples of the SFT-40 changed the D1's step-down by 40 s. -> Every
  combination other than the own LED is called an estimate.
- [Curves read from charts] -> Followed by program; SFT-25R and W1 also read by eye (at most 9 mV and 1 % apart), all checked against the tables in the datasheets, raw points kept.
- [Silent change of a default] -> The number lists of all seven lights are compared bit by bit with those before the change, and all plant traces too.
- [Data for the page grows] One list per light and LED, about 40 in all. -> Measure; if above 100 kB, share the light part.

## Migration Plan

Step 1 adds keys to existing files without changing a value. Each step can be reverted alone. Old scenarios and API clients stay valid: all
new fields are optional or additional.
