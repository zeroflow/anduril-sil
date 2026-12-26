# Tasks

## 1. Model properties

- [x] 1.1 Optional `flux_drop_per_k` of an LED model, in the operating point of both driver kinds; unit test `TestFluxDrop` passes
- [x] 1.2 Optional body node (`c_body_j_per_k`, `k_head_body_w_per_k`) with its share in the stability limit; unit test `TestBody` passes
- [x] 1.3 Validation of both; new cases in `TestInvalidModels` pass
- [x] 1.4 `plant/README.md` documents the keys
- [x] 1.5 Plant traces of the D3AA and D4K suites are byte-identical to those of the base commit (`cmp`)

## 2. Values of the X4 Stellar

- [x] 2.1 Recording copied unchanged to `docs/hardware-checks/data/x4-2026-12-26.csv` (checksum equal)
- [x] 2.2 Fitted values in `x4-stellar.toml` and `ffl351a.toml`, each marked as measured, fitted or estimated; the X4 unit and e2e tests pass

## 3. Check against the measurement

- [x] 3.1 `docs/hardware-checks/x4-turbo.json` and `TestX4TurboMeasured`: fails with the old values, passes with the new ones
- [x] 3.2 The phone recording of 2026-12-24 compared with the new model as an independent check; result in `x4-stellar.md`

- [x] 3.3 Second recording copied unchanged, run blind against the values of 2.2, then used for the flux curve up to 2.75 A and the flux drop; `TestX4TurboMeasured` covers both runs, with four known misses in run 2

## 4. Documentation and suites

- [x] 4.1 `docs/hardware-checks/x4-stellar.md`: result, disturbance of run 1, new predictions, measured and estimated values
- [x] 4.2 Suites of all targets and backends pass; goldens re-recorded only where the plant change moves them, with the reason (none moved: plant scenarios have no golden)
- [x] 4.3 README table of `asil compare` updated from a new run

## 5. Gate

- [ ] 5.1 `make test`, `make test-c`, `make e2e`, the four `asil check` runs, `asil compare`, `openspec validate --strict` pass. Open: everything passes except `asil compare` on `plant-thermal` (and `TestX4Compare` in `make e2e`, which runs it): design.md, Risks. Needs a decision of the maintainer
