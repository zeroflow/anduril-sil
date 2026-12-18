# Tasks

## 1. Model library (plant-library)

- [x] 1.1 Add `github.com/pelletier/go-toml/v2` and create `internal/plant` with the model types for light (`dac-ranges` driver, ranges, enable pins, boost, LED ref, thermal, battery form factors and default), LED (Vf and flux tables over current, lm/W) and battery (OCV and optional Ri table over state of charge, scalar Ri, RC pair, capacity, form factor); verify `go build ./...` passes
- [x] 1.2 Implement the loader: id from the file name, `schema = 1`, `DisallowUnknownFields`, validation (required keys, increasing axes, non-negative resistance/capacity/heat capacity, efficiency in (0, 1], thermal time constants >= 0.1 s), `invalid_model` naming file and parameter, `unknown_model` with `detail.candidates`, the light model found by target (`no_light_model`), the form-factor check (`battery_incompatible` naming the cell's and the accepted form factors), and `Resolve(repo, target, battery)` returning one self-contained JSON-serialisable config; register the four error codes; verify loader unit tests over temp dirs cover every error and `TestRegistryMatchesCallSites` passes
- [x] 1.3 Write the model files with a `source` key and estimate comments: `plant/lights/emisar-d3aa.toml`, `plant/leds/nichia-519a.toml`, `plant/batteries/{li-ion-14500,nimh-aa,alkaline-aa,samsung-50s,sony-vtc6}.toml`, and `plant/README.md` documenting the file schema with units; verify a unit test loads every shipped file and finds the five battery ids

## 2. Plant model (plant-model, pure)

- [x] 2.1 Implement the commanded LED current of `dac-ranges` (DAC data and shift, Vref code table, ranges by pin condition, enable pins) and the plant's view of the output channels; verify a unit test evaluates ramp levels 1..150 from the pinned fork's `hw/hank/emisar-d3aa/anduril.h` (rising, level 150 = 2001 mA ±5 %, level 1 = 0.02 mA ±50 %) and that boost-off gives 0
- [x] 2.2 Implement the electrical solution per segment (D6: LED power from Vf table, constant-power battery draw, input current limit, maximum-power point, bisection for the delivered LED current, UVLO), the battery integration (D7: coulomb counting clamped at 0, exact RC step, OCV and Ri tables) and the two-node thermal model; verify unit tests for NiMH turbo limited (i_bat = limit, i_led < cmd), Li-ion level 50 not limited, alkaline sag and recovery (step then relaxation), higher level drains faster, head heats before the driver, cooling to within 1 C of ambient
- [x] 2.3 Implement `Plant` with output observation, piecewise `Step` to a tick boundary (D2), ambient changes, boot inputs (OCV at soc, ambient) and rounded change-only `vbat`/`temp` inputs and `plant.*` debug values (D8); verify unit tests that charge and heat do not depend on how a tick is split into segments, rounding is half away from zero, and an idle plant at ambient emits no repeated values

## 3. Supervisor and control (asil-instance, asil-sim-control)

- [x] 3.1 Carry the resolved plant config in `spec.json` and `run.json`; in the driver, end grants at 10 ms boundaries while a plant runs (manual and real time), feed output changes to the plant, and at each boundary step it, emit `plant.*` `out` events and the new `vbat`/`temp` as `in` events before queued inputs of that time; boot with the plant's inputs; verify driver unit tests with a scripted session (inputs only at multiples of 10000 µs, the boot inputs, plant outs on change, identical events for two identical runs)
- [x] 3.2 Add the `ambient` input (-40 to 60 C) to the control surface; `set` refuses `vbat`/`temp` with a plant and `ambient` without one (`wrong_mode`, nothing applied); add `Status.Plant` (`null` without a plant; light, battery, ambient and each `plant.*` value); verify control and driver unit tests
- [x] 3.3 Add `up --plant auto|on|none`, `--battery`, `--soc`, `--ambient`; `--vbat`/`--temp` with a plant and plant flags with `--plant none` fail with `invalid_argument`, ranges with `value_out_of_range`, model errors before anything starts; `up` reports the plant; verify CLI and lifecycle unit tests for the flag combinations and that `--target fake` starts without a plant
- [x] 3.4 Update README (`up` flags, `set ambient`, status `plant`, the plant and its model files, BREAKING default for the D3AA, no brown-out); verify every command in the README example runs as written against a D3AA instance

## 4. Scenario files (plant-model "Plant in scenario files")

- [x] 4.1 Parse an optional `plant` block (battery, soc, ambient); with it, reject `vbat`/`temp` in initial inputs and events (`invalid_scenario`) and accept `ambient` events; run the plant in `scenario.Run` on the same tick grid and boundary order as the driver; `asil run` resolves the models for `--target`; verify scenario unit tests and that the trace of `e2e/testdata/d3aa-click.json` is unchanged byte for byte

## 5. End-to-end against the D3AA firmware

- [x] 5.1 Make the existing e2e tests that rely on fixed inputs pass `--plant none`, and add e2e tests for the instance surface: default plant on the D3AA, `--plant none` boot inputs, `--vbat` with plant refused, `--soc 1.5`, unknown/incompatible/new-cell batteries, `set vbat` and `set ambient` in both modes, status `plant`, `watch --ch 'plant.*'` lumens, `vbat`/`temp` only at 10 ms multiples, idle without `temp` events, load lowers `vbat`, two manual runs identical, scenario with plant byte-identical twice; verify `make e2e` passes
- [x] 5.2 Add e2e tests for the closed-loop behaviours (empty 14500 steps down and ends off, full NiMH at level 50 holds, empty NiMH steps down, alkaline sags then steps down and recovers, turbo heats and regulates below 60 C staying on, higher level drains faster, head heats first, warmer ambient, cooling), tuning only estimated parameters within their sources; a scenario the firmware itself contradicts is documented under "Known firmware behaviour" and raised with the user before archive; verify `make e2e` passes
- [x] 5.3 Measure plant mode: 10 min of sim time in manual mode in under 60 s wall time; verify with an e2e test that logs the time and fails over budget

## 6. Integration

- [x] 6.1 Run the full suite (`make test`, `make e2e`, `make test-c`, `go vet`) on a clean build and confirm the change validates (`openspec validate p2-plant-d3aa`)

## Workflow follow-up

- Review with the user, commit, then archive the change and sync specs.
