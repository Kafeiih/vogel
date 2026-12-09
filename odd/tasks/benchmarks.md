Objective: micro-benchmarks for vogel's per-request and per-step hot paths, plus a CI job that compares each pull request against its base and fails only on allocation regressions.
Branch: feat/benchmarks from master `dbbb039`. Delivery: ask-on-risk. Forecast ~900 authored lines. Test runner: `go test ./...`, `go test -run '^$' -bench . -benchmem ./<pkg>/`, `.github/scripts/bench-gate_test.sh`, golangci-lint v2.13.2.

## Specs

- **S1 Source.** Vogel should give the "optimización extrema" advantage of an in-house engine: "Permite a los desarrolladores controlar hasta el último megabyte de memoria del hardware". In a backend that means measuring the hot paths and catching regressions. Today there is one benchmark (`audit/redact_bench_test.go`) and CI runs none.
- **S2 CI gate.** Decision: "Gate allocs, ns informa (Recommended)" — "Compara PR vs master con benchstat en el mismo runner. Falla si allocs/op o B/op suben de forma significativa; ns/op solo aparece en el resumen del job. Sin falsos rojos por ruido."
  - Runs on pull requests only (it needs a base). Base and head benchmarks run in the same job and runner; benchstat (pinned version) compares them.
  - Fails when a benchmark present on both sides shows a statistically significant increase (benchstat does not print `~`) in allocs/op above 1% (amended, L8), or in B/op above 5%. ns/op never fails.
  - The full benchstat table goes to the job summary. Benchmarks present on one side only are not compared.
  - The decision logic lives in `.github/scripts/bench-gate.sh` with its own `bench-gate_test.sh`, like `code-changed.sh`.
- **S3 Benchmarks.** One `*_bench_test.go` per package, `b.ReportAllocs()`, no Postgres/network/Docker, deterministic inputs, short enough that `-count 6 -benchtime 100ms` over the whole repo stays within a few minutes per side. Targets (from the hot-path map): httpx/middleware stack, httpx/response writers, request decoder and param parsers, validation, logger context handler with reqctx, workflow Open+Move on the in-memory fake and Definition lookups, action registry lookup (exact, prefix, miss), idempotency Fingerprint and HTTP middleware, auth/zitadel Authenticate with the fake verifier.
- **S4 Docs.** CONTRIBUTING explains how to run the benchmarks locally, how to compare with benchstat, and what the CI gate fails on. CHANGELOG `Agregado` entry.

Assumption: the Benchmarks job is not added to master's required checks by this change; making it required is a repository setting for the maintainer.

## Tasks

| ID | Specs | Route | Status | Evidence |
|----|-------|-------|--------|----------|
| T1 | S2 S4 | inline | done | `c5eb022`; RED: gate missing, then blank-line case failed (`awk: field -1`) on real benchstat output |
| T2 | S3 (httpx, request, validation, logger, reqctx) | delegated (parallel unit A) | done | see Log L5 |
| T3 | S3 (workflow, action, idempotency, auth/zitadel) | delegated (parallel unit B) | done | see Log L5 |

Route evidence: T2 and T3 are independent units with disjoint edit surfaces (different packages), each several files, launched together; T1 runs inline meanwhile. Risk: T1 item 5 (CI) — independent verifier at the end; T2/T3 test-only files, Risk: none.

## Log

- L1 2026-12-09 Oscar: "ok, ahora vamos en el como funciona RAGE para rockstar, necesito que vogel sea para mi" (four advantages pasted: independencia, optimización extrema, ecosistema unificado, velocidad de trabajo). Asked which to start with, Oscar: "Bench".
- L2 2026-12-09 Oscar chose the gate policy: "Gate allocs, ns informa (Recommended)".
- L3 2026-12-09 benchstat `-format csv` checked locally (x/perf v0.0.0-20261208171149-96dec0409c4f): one section per unit (`sec/op`, `B/op`, `allocs/op`), header row `,<unit>,CI,<unit>,CI,vs base,P`, delta column `~` when insignificant, e.g. `+4062.50%,p=0.002 n=6` when significant.
- L4 2026-12-09 T1: gate tests pass on gawk and on mawk 1.3.4 (ubuntu:24.04 container, the runner's awk). Real benchstat output with a fake allocs regression exits 1; identical runs exit 0.
- L5 2026-12-09 T2 (32 sub-benchmarks) and T3 (27): writers reported vet, tests and golangci-lint clean, allocs/op identical across counts; B/op jitters ≤0.1%, under the 5% margin. Seam check: `go test ./...` OK, golangci-lint 0 issues, two full runs (`-count 6 -benchtime 100ms ./...`, 71 s each locally, 558 lines) through benchstat and the gate: exit 0.
- L6 2026-12-09 Independent verifier (T1, item 5): S2 and S4 pass, no blockers. Correction batch: CI base is now `HEAD^1` of the merge checkout (pull_request.base.sha goes stale when master advances); CONTRIBUTING local flow uses a worktree instead of `git stash` (which compared the code against itself once committed); verifier probes added to bench-gate_test.sh (scientific notation, n=3+6, n=1, doubled quotes). Gate tests OK on gawk and mawk.
- L7 2026-12-09 Native review (granted; lenses resilience, reliability) over dbbb039..8465ce8: approved and acknowledged (lineage review-2364c405b660303f, authority burned). One non-blocking suggestion R4-001: a broken benchmark on the base side fails the job before Compare; base failure could be treated as informational. Left as follow-up.
- L8 2026-12-09 First CI run on PR #248: Benchmarks failed with a false red, `Record_Redaction/hook_returns_named_map_every_key/depth=128/width=10-4,443934,0%,443969.5,0%,+0.01%,p=0.004 n=6` on unchanged audit code (encoding/json jitter). allocs/op now fails only above 1%, which keeps the decision's intent ("Sin falsos rojos por ruido") and still catches one more alloc on counts under 100. gitleaks flagged the 32-hex request ID in httpx/response benchmarks as generic-api-key (scans full history, so a code change cannot clear it); exact-string allowlist added, like the existing ones.
- L9 2026-12-09 Oscar: "ve lo pendiente". R3-001: allocs/op also fails above 200 allocs (worst jitter measured: 67 on 2.57M, 35.5 in CI), so the 1% no longer hides thousands of allocs on the largest audit benchmarks. R4-001: a base-side benchmark failure is a warning and the partial base is compared; a head failure still fails the step (simulated with a scratch module: base broken exit 0, head broken exit 1). Branch fix/bench-gate-followups.
- L10 2026-12-09 Review of 9786f76 approved and acknowledged (lineage review-435dece6b9d22d08) with warnings: a wholesale base failure leaves the gate comparing nothing while the job stays green. Kept the R4-001 behaviour (a broken master must not fail the PR) but made it loud: the Compare step now prints "La base fallo: se compararon N de M benchmarks del PR." as an annotation and at the top of the job summary (simulated: 1 of 2, exit 0). Boundary tests added for the 200-alloc cap (+200 passes, +201 fails).
- L11 2026-12-09 Review of 842e3f4 approved and acknowledged (lineage review-7d3cb2f8091111d0) with a real bug: the count matched bare `Benchmark...` lines, but without -v go test prints the name before running and a failure appends `--- FAIL` to that line, so a benchmark that failed on the base counted as compared. Counting moved to `.github/scripts/bench-compared.sh` (only lines with an iteration count and a value) with its own test (RED: script missing; GREEN on gawk and mawk; real runs give 93 93).
