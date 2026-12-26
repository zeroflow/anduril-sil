## 1. Split

- [x] 1.1 Makefile: `E2E_GOLDEN`, `e2e-golden`, `e2e-rest`; `make e2e` unchanged
- [x] 1.2 Workflow: job `e2e-golden`; the `test` job runs `make e2e-rest`
- [x] 1.3 README: commands table and CI section

## 2. Verification

- [x] 2.1 Run both groups with `-json`: together they ran every test of `go test -list`, none twice, none skipped
