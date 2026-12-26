## Context

The e2e tests are one Go package and run one after another. `t.Parallel()` is
not safe: tests build patched firmware into a shared folder without a lock,
and several use `t.Setenv`.

## Decisions

- **One pattern, `-run` and `-skip`.** The Makefile variable `E2E_GOLDEN`
  goes to `go test -run` in one target and to `go test -skip` in the other. A
  test is therefore always in exactly one group, a new one too. A list of test
  names per job could miss a new test.
- **The name decides.** `Goldens$|Compare$` matches five tests with 205 of
  386 s in a local run.
- **Same setup for both jobs.** Both groups need the D3AA, X4 Stellar and D4K
  firmware including the AVR images. The unit and C tests stay in `test`.

## Risks / Trade-offs

- The base firmware is built in both jobs → accepted; the run gets shorter,
  the runner minutes go up.
- A slow new test makes one group longer → rename it or change the pattern.
