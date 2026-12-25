# Plant models

The plant (`internal/plant`, changes `p2-plant-d3aa` and
`p4-attiny1616-lume-x1`) reads its models from
TOML files in this directory, at `asil up` and `asil run`, from the repo
that `asil` finds (`$ASIL_REPO`, the working directory, the executable).
A model's id is its file name without `.toml`. Every file has
`schema = 1` and a `source` naming where its values come from; values
that are estimates say so in a comment. Unknown keys are errors
(`invalid_model`, naming the file and the key).

Adding a cell or an LED is one new file: no code change, no rebuild.

## lights/ID.toml

A light model belongs to the target that its `target` names; a target
without one runs without a plant (`--plant none`, or `no_light_model` with
`--plant on`).

| Key | Unit | Meaning |
|---|---|---|
| `target` | | firmware target, e.g. `hank/emisar-d3aa` |
| `driver` | | driver kind; only `dac-ranges` |
| `dac.data_ch`, `dac.shift`, `dac.bits` | | sim-bus channel of the DAC data register; the value is `bits` wide, `shift` bits up |
| `dac.vref_ch`, `dac.vref_mask`, `dac.vref_v` | V | reference register channel, the mask of its selector bits, and the volts per masked value (keys are register values: `{ "0" = 1.024 }`) |
| `dac.scale` | V/V | sense volts per DAC volt |
| `enable.NAME = { ch, bit, level }` | | pins that must all hold for any LED current |
| `[[ranges]] when = { ch, bit, level }`, `rsense_ohm` | Ω | current ranges, first match wins; a range without `when` always matches |
| `boost.efficiency` | | (0, 1] |
| `boost.i_in_max_a` | A | input (battery) current limit |
| `boost.vin_min_v` | V | UVLO: a load that would pull the cell below it makes the boost hiccup |
| `boost.vin_hiccup_v` | V | average cell voltage while hiccupping, in [0, `vin_min_v`] |
| `led.model`, `led.series` | | LED id and the number of LEDs in series |
| `led.parallel` | | optional: number of equal strings in parallel (default 1); the driver current splits equally |
| `thermal.c_head_j_per_k`, `thermal.c_driver_j_per_k` | J/K | heat capacity of the head (LEDs) and of the driver board (MCU temperature sensor) |
| `thermal.k_head_driver_w_per_k`, `thermal.k_driver_ambient_w_per_k` | W/K | conductances head to driver and driver to ambient; the smallest time constant C/k must be at least 0.1 s |
| `battery.default`, `battery.form_factors` | | default battery id and the form factors the light takes |
| `[aux] r/g/b = { ch, out, bit }` | | optional: passive aux RGB pins, `ch` the port direction channel (`reg.port<x>_dir`), `out` the same port's output channel, `bit` 0 to 7; output low = off, input with pull-up = low, output high = high (sil-invariants aux colour) |
| `[clamp] pin = { ch, bit, level }` | | optional: the pin that forces the LED output to zero at `level` (D3AA IN- NFET); without it the power-off invariant is `not_applicable` |

The commanded LED current is `code / 2^bits * vref * scale / rsense`.

## leds/ID.toml

One LED. `i_a` (A, from 0, increasing), `vf_v` (V) and `flux_lm` (lm) are
tables over the current, interpolated linearly and extended beyond the
last point; neither may decrease. `lm_per_w` (lm per optical W) turns
flux into the optical power that does not heat the head.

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
takes the `sony-vtc6` (18650). Neither fits the D3AA.
