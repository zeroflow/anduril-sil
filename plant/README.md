# Plant models

The plant (`internal/plant`, changes `p2-plant-d3aa`,
`p4-attiny1616-lume-x1` and `p5-simavr-attiny1634`) reads its models from
TOML files in this directory, at `asil up` and `asil run`, from the repo
that `asil` finds (`$ASIL_REPO`, the working directory, the executable).
A model's id is its file name without `.toml`. Every file has
`schema = 1` and a `source` naming where its values come from; values
that are estimates say so in a comment. Unknown keys are errors
(`invalid_model`, naming the file and the key).

Adding a cell or an LED is one new file: no code change, no rebuild.

The physics behind the models are in one place, `internal/plant/physics.hpp`: C++, so that `asil` and a browser
can use the same. Go reads and checks the files here and hands a model over as a list of numbers
(`internal/plant/words.go`). The results do not depend on the machine, to the last bit, which
`internal/plant/testdata/checks` holds for every light; what a new physical effect needs is a field in
`model.go`, its check in `load.go`, and its number in `words.go` and `plant.cpp`.

## lights/ID.toml

A light model belongs to the target that its `target` names; a target
without one runs without a plant (`--plant none`, or `no_light_model` with
`--plant on`).

| Key | Unit | Meaning |
|---|---|---|
| `target` | | firmware target, e.g. `hank/emisar-d3aa` |
| `brand`, `name` | | what people read, in this order: the brand that the light is sold as, and its name ("Emisar D4v2 (FET+1)"). The brand is written here only. Both or none; without them the id is shown |
| `tier`, `tier_source` | | how much of the light with its own LED was measured: `measured` (this light; `tier_source` is its report in `docs/hardware-checks`), `derived` (its type of driver, in another light) or `estimated` (nothing). With another LED `measured` becomes `derived`; that is not written down |
| `driver` | | driver kind: `dac-ranges` (DAC, sense resistors, boost converter; keys `dac`, `enable`, `ranges`, `boost`) or `linear-pwm` (current sinks set by PWM; key `channels`). A key of the other kind is an error |
| `dac.data_ch`, `dac.shift`, `dac.bits` | | sim-bus channel of the DAC data register; the value is `bits` wide, `shift` bits up |
| `dac.vref_ch`, `dac.vref_mask`, `dac.vref_v` | V | reference register channel, the mask of its selector bits, and the volts per masked value (keys are register values: `{ "0" = 1.024 }`) |
| `dac.scale` | V/V | sense volts per DAC volt |
| `enable.NAME = { ch, bit, level }` | | pins that must all hold for any LED current |
| `[[ranges]] when = { ch, bit, level }`, `rsense_ohm` | Ω | current ranges, first match wins; a range without `when` always matches |
| `boost.efficiency` | | (0, 1] |
| `boost.i_in_max_a` | A | input (battery) current limit |
| `boost.vin_min_v` | V | UVLO: a load that would pull the cell below it makes the boost hiccup |
| `boost.vin_hiccup_v` | V | average cell voltage while hiccupping, in [0, `vin_min_v`] |
| `[[channels]] name`, `duty_ch`, `full_scale`, `max_a`, `leds`, `enable` | A | `linear-pwm`: one channel each; its current is `max_a` times `duty_ch / full_scale` while `enable` holds, split over `leds` LEDs in parallel. `led.series` is 1 and `led.parallel` absent |
| `[[channels]] top_ch` | | optional: the register that holds the period of the PWM, where the firmware changes it with the level (Emisar D4v2 and D1: `reg.icr1`). The duty is then `duty_ch / top_ch`; `full_scale` holds until the period is known |
| `[[channels]] r_tube_ohm` | Ω | optional, not with `switched`, needs the thermal body: resistance between cell and LEDs outside the driver board (springs, wires, contacts) of a channel with a regulator. The current is what the duty asks for, as long as the cell's voltage is enough for LEDs and resistance; below that it is what the voltage allows. The resistance's heat goes to the body, and only the rest of the spare voltage heats the driver |
| `[[channels]] switched` | | optional, for one channel: a FET without a regulator. `max_a` flows while it is on, and the duty is the share of time it is on. Light, power and cell current are then the time means of the two states. Without it a channel carries the mean current steadily, which gives too much light at part duty. While it is on, its current is that of all channels together |
| `[[channels]] r_ohm` | Ω | optional, with `switched`: resistance between cell and LEDs. The current while on then follows from the cell's voltage; `max_a` only limits it. Its heat goes to the driver |
| `[[channels]] r_body_share` | | optional, with `r_ohm` and the thermal body: share of `r_ohm` outside the driver board (springs, wires, contacts), [0, 1]. Its heat goes to the body instead of the driver |
| `[[channels]] rise_share` | | optional, with `switched`: time constant with which the current rises after switching on, as a share of the PWM period, [0, 0.5) |
| `led.model`, `led.series` | | LED id and the number of LEDs in series |
| `led.parallel` | | optional: number of equal strings in parallel (default 1); the driver current splits equally |
| `led.voltage_v` | V | optional: voltage class of the LEDs that the board has places for, 3, 6 or 12; default: that of `led.model`. Other LEDs must have the same |
| `optic` | | optional, 0.3 to 1, default 0.80: share of the light that gets through optic and glass. Used only with another LED than the light's own, whose table already holds it. 0.80 is an estimate |
| `thermal.c_head_j_per_k`, `thermal.c_driver_j_per_k` | J/K | heat capacity of the head (LEDs) and of the driver board (MCU temperature sensor) |
| `thermal.k_head_driver_w_per_k`, `thermal.k_driver_ambient_w_per_k` | W/K | conductances head to driver and driver to ambient; the smallest time constant C/k must be at least 0.1 s |
| `thermal.c_body_j_per_k`, `thermal.k_head_body_w_per_k` | J/K, W/K | optional, both or neither: a second heat store behind the head (tube and cell), which exchanges heat with the head only |
| `thermal.sensor_delay_s` | s | optional: time constant with which the MCU's temperature sensor follows the driver board, for a board whose hot part is not next to the MCU. `plant.t_driver` stays the board; only the firmware's reading lags |
| `battery.default`, `battery.form_factors` | | default battery id and the form factors the light takes |
| `[aux] r/g/b = { ch, out, bit, pull }` | | optional: passive aux RGB pins, `ch` the port direction channel (`reg.port<x>_dir`, or `reg.ddr<x>` on the attiny1634), `out` the same port's output channel (`reg.port<x>_out` or `reg.port<x>`), `bit` 0 to 7; output low = off, input with pull-up = low, output high = high; `pull` is the pull-up register `reg.pue<x>` on the attiny1634, where an input without pull-up is off (sil-invariants aux colour) |
| `led.count`, `aux.place` | | optional, for display only: the number of LEDs, where the channels of a `linear-pwm` driver do not all feed the same ones; `front` (default) or `button` |
| `[aux1] pin = { ch, out, bit, pull }`, `place` | | optional: the single extra LED (the firmware's `AUX1_LED`) with its place, `front` or `button`. Levels as for `[aux]`. On the attiny85, which has no pull-up register, `pull` is the same channel as `out` |
| `output_factor` | | optional, 0.5 to 2, default 1: corrects the lumens that the plant reports (`plant.lumens`) for this light, where optic, flux bin or the scale of the sources are off. Heat, currents, percent and the firmware's inputs do not change: the optical power for the heat keeps using the flux of the LED model. An estimate; the comment names source and spread |
| `lumens_basis` | | optional, for display only: in a few words, what the absolute light rests on |
| `[simple_ui] eeprom`, `default` | | optional, for display only: address of the firmware's `simple_ui_active` in the EEPROM, and its value while that is blank |
| `[anduril] model`, `mcu` | | optional: model number in the firmware's version string, and the chip; the browser core needs them to recognise images |
| `[dither] steps`, `period_cycles`, `registers` | | optional, for a light whose plant reads a level `pwm.*`, which is a variable of the firmware: the PWM register that an interrupt dithers to each level, the number of PWM periods over which its mean is exactly the level, and the CPU cycles of one. The browser core uses them for an image without symbols |
| `[measured] sensor_offset`, `source` | C | optional, for display only: error of the temperature sensor of the one light that the recordings were taken from, and the document that says so. `asil up --sensor-offset` and a scenario's `sensor_offset` apply one |
| `[aux_pwm] run_ch`, `r_ch`, `g_ch`, `b_ch`, `full_scale` | | optional: the timer that drives the aux RGB pins while `run_ch` is not 0; duty = channel / `full_scale` |
| `[clamp] pin = { ch, bit, level }` | | optional: the pin that forces the LED output to zero at `level` (D3AA IN- NFET); without it the power-off invariant is `not_applicable` |

The commanded LED current of `dac-ranges` is `code / 2^bits * vref * scale / rsense`.
On the boost driver 0273 a PWM is the DAC: `data_ch` is its dithered level, and its fixed
period stands in for the reference.

With `linear-pwm` the battery gives the current that the LEDs carry, and the
voltage between cell and LEDs becomes heat in the driver. When the cell under
load has less voltage than a channel's LEDs need, that channel carries the
current the voltage allows. The voltage drop of the sink itself is not modelled.

## leds/ID.toml

One LED.

| Key | Unit | Meaning |
|---|---|---|
| `maker`, `type`, `variant` | | what people read, in this order: who makes the LED, the type, which several files can share (`519A`), and optionally what tells this file from others. The maker is written here only; the pages show maker and type ("Nichia 519A") |
| `house_brand` | | optional, true: `maker` is the shop that sells the LED under its own brand. Who makes it is not known, and there is no datasheet |
| `voltage_v` | V | voltage class of one LED: 3, 6 or 12 |
| `i_a`, `vf_v`, `flux_lm` | A, V, lm | tables over the current: from 0, increasing; read in straight lines and extended beyond the last point; neither voltage nor flux may decrease |
| `lm_per_w` | lm/W | lumens per optical watt: gives the optical power, which does not heat the head |
| `flux_drop_per_k` | 1/K | optional: share of the flux that is lost per kelvin of the head above 25 C; `flux_lm` then holds for a head at 25 C. The LEDs are hotter than the head by an amount that depends on the current: that part of the loss is in `flux_lm`. Without this key the flux depends on the current alone |
| `flux_at` | | `led`: of the bare LED, for every light; `front`: what leaves one light, with the loss in its optic. Then `only_for` is needed |
| `only_for` | | the ids of the lights that this file was fitted to; it is refused in others |
| `rated_a` | A | optional: highest continuous current that the maker allows; missing when nobody states one |
| `rated_from` | | the document of `rated_a`, when none of the sources is a datasheet |
| `[[sources]]` | | where the tables come from, in order of current and without a gap up to their end: `kind` (`datasheet`, `test`, `recording`, `estimate`), `document`, `url` (not for recordings and estimates), `from_a`, `to_a`; optional `revision`, `date`, `conditions`, `bin`, and for a test `destroyed` |

Files with `flux_at = "led"` are computed: `go run ./cmd/ledtable` makes them from `leds/raw/ID.toml`, which holds the
points as they were read from datasheet and test, with the document's own temperature. The command turns them into
values for a head at 25 C, with the junction warmer by its own heat (`rth_k_per_w`), and joins a test to the last point
of the datasheet: a constant step in voltage, a factor in light. So one tested sample gives the shape above the
datasheet, not the level. Tables end where the tested light is brightest. A test of `cmd/ledtable` fails when a file
does not follow from its points.

The other files belong to lights that were modelled before LEDs could be chosen; most were adjusted to recordings.

### Another LED

`--led`, `plant.led` in a scenario and `asil light --led` put another LED into a light: as many as it has, wired the
same way. It must have the voltage of the places on the board and must not be fitted to another light; else the answer
is `led_incompatible`. What belongs to the light stays: driver, resistances, heat, sensor. What was adjusted with the
light's own LED goes: `output_factor`. The flux of the new LED is multiplied with `optic`.

This is a model of a light nobody measured. Known weak points:

- Whether the LED fits under the optic is not checked, and the light lost in the optic depends on the LED.
- Behind a FET the voltage of the LED sets the current. Samples differ by about 0.2 V at high current, which is 1 to 2 A.
- The bench allows more current than `rated_a` and shows it (`light.leds` in the state). It simulates no damage.
- Above the end of its table an LED goes on in a straight line, so it never gets darker, as a real one does soon after.
  The W1 in the Emisar D1 is the one case among the lights and LEDs here: 6.9 A at turbo, tested to 5.6 A.
- The full-power current of the Emisar D4S is a fixed estimate, so there it does not follow the LED.

One LED type per light is what is built. The state and the catalogue already list LEDs per channel; a light with
different LEDs on its channels, and boost drivers with several channels, are a later change.

The LEDs for every light, from datasheets and tests:

| File | LED | Datasheet to | Test to | Rated |
|---|---|---|---|---|
| `nichia-519a-5000k-r9080` | Nichia 519A, 5000 K | 2.4 A | 7.6 A | 2.2 A |
| `luminus-sst20-6500k` | Luminus SST-20, 6500 K | 3 A | 6.8 A | 3 A |
| `luminus-sft25r-6500k` | Luminus SFT-25R, 6500 K | 7.5 A | 8.2 A | 5 A |
| `luminus-sft40-n5` | Luminus SFT-40, 6500 K | 8 A | 14.2 A | 8 A |
| `osram-cslnm1` | Osram W1 (CSLNM1.TG) | 3.3 A | 5.6 A | 3 A |
| `ffl351a-3700k` | FireFlies FFL351A, 3700 K, a house brand: its maker is not known | none known | 8.4 A | not known |
| `cree-xhp70-3-hi-6v` | Cree XHP70.3 HI, 5000 K, wired for 6 V | 7.2 A | 19.8 A | 7.2 A |

The Cree needs 6 V, and no light here has a place for it: each refuses it. It is there for a later light.

The charts of the SFT-25R and the W1 were read twice, by following the curve and by eye. The two differ by at most 9 mV and
1 % (SFT-25R) and by 5 mV and 1 % (W1). What was read meets the tables in the datasheets within 2 %, but for the SFT-40
at 0.7 A, where its own chart and table differ by 3.5 %: the test allows 3 %, and 4 % at this one point.

**Missing:** NTG35, a house brand of the shop of Emisar and Noctigon; who makes it is not known. Neither a datasheet nor a
test with numbers was found, so there is no file. It is to be researched
later.

The recordings measured the light in percent only, so absolute lumens are an estimate for every light.

## batteries/ID.toml

| Key | Unit | Meaning |
|---|---|---|
| `form_factor` | | e.g. `AA`, `14500`, `18650`, `21700` |
| `capacity_ah` | Ah | charge from full to empty |
| `soc` | | state-of-charge axis, increasing from 0 to 1 |
| `ocv_v` | V | open-circuit voltage at each `soc` point, not decreasing |
| `ri_ohm` or `ri_ohm_soc` | Ω | internal resistance, a scalar or a table over `soc` |
| `rc_r_ohm`, `rc_tau_s` | Ω, s | one RC pair for the relaxation after a load change |

`samsung-50s` (21700) is the default cell of the X4 Stellar, which also
takes the `sony-vtc6` (18650); the Emisar D4K has the same default and takes both. For the Emisar D4S it stands in for a 26650
of about the same capacity (estimate). The `sony-vtc6` is the default of the Emisar D4v2, the 0273 and the Emisar D1. Neither fits the D3AA.
