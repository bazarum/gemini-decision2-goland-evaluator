---
name: metrics-example-verification
description: Consult this entry to verify the published metrics example or test report.Write for metrics and artifact preservation on collision.
metadata:
  tipo: metodologia
commit: 00e2a80
last_sync: 2026-12-21T06:14:56Z
---

# Independently verifying the run metrics example

Use the verifier when changing the complete JSON example or reviewing whether
its published metrics follow the artifact contract. Run it from the repository
root.

```sh
go run ./scripts/verify-metrics-example.go vault/spec/metrics.md
```

The verifier recomputes the summary from the example's answer rows, schema
version, and effective `summary.run` parameters. It checks the stored `correct`
and `fallback` indicators against independently derived values and compares the
published summary by path using the contract's absolute tolerance of `1e-9`
for fractional values. It also sets the expected `summary.targets.a.accuracy`
to `0` in memory and checks that the comparator reports exactly one discrepancy
at that path. The command exits with a nonzero status if either check fails.
[Run metrics and outputs](../spec/metrics.md),
[internal recomputation](../spec/metrics.md#internal-recomputation).

## Verification evidence

- `vault/spec/metrics.md` at `8e749d5` introduced the versioned contract and
  complete example. At `80315f7`, the example corrected the six `choice`
  Brier values across the target totals and the `hard` and `wrong_expected`
  tags. With `x` as the expected option, the example yields `1.62` for
  target `a` and `1.28` for target `b`.
  [Initial specification](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/8e749d5f09b03088f25d075e80da65218b2b8d50/vault/spec/metrics.md),
  [corrected example](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/80315f76bb4351a98536737da272819e3b77e66b/vault/spec/metrics.md#complete-example).
- The approved independent recomputation matched all 278 summary paths
  across six rows at `1e-9`. It covered the zero score index, the explicit
  zero output tariff, `null` accuracy at zero coverage, and `null` score
  error for `b`. The in-memory mutation produced one isolated discrepancy at
  `summary.targets.a.accuracy`. The acceptance record is in
  `plan/aaaaa-evaluador-pregunta-a-modelos-de-de/07.md`, lines 56–63.

## Testing `report.Write` with synthetic outcomes

`TestWriteRunMetrics` calls `report.Write` directly with an in-memory
`report.Input` and writes to `t.TempDir()`. The fixture supplies synthetic
`runner.Outcome` values for seven items across two targets, with explicit
pair durations, normalized answers, usage, model tariffs, and attempt
histories. Compute expectations from the fixture independently of the
writer's normalization and aggregation, then check all three artifacts.
[Synthetic input in `internal/report/report_test.go:188–276` at `d3e853a`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/d3e853aede17e96ac23d1263a053d276a1e9002b/internal/report/report_test.go#L188-L276).

- In `answers.jsonl`, check one row per target–item pair and compare the
  `correct` values for `noul`, `choice`, and `score`. With the expected
  score index `0` and tolerance `0.25`, a score of `0.25` is correct and
  `0.375` is incorrect. The failed `b/missing` row has `null` correctness
  and fallback, plus 90 ms latency and terminal class `network`.
- In `summary.json`, target `b` includes answers at confidence exactly
  `0.8`, yielding coverage `3/6` and accuracy `1/3` at that threshold.
  At threshold `1`, both targets have coverage `0` and accuracy `null`.
  Check both Brier scores, mean absolute score error, per-direction tokens,
  and tag breakdowns against the fixture. The measured zero on
  `b/binary` yields p50 and p95 of `0` for `b`'s `false_premise` tag.
  Including the failed 90 ms pair shifts `b`'s p50 from 30 to 40 ms and
  p95 from 60 to 90 ms.
- The history for `b/missing` contains one `overloaded` attempt and two
  `network` attempts. Count its terminal class `network` once for the
  failed row. The recovered `model_missing` on `a/agree`
  contributes a fallback win for `m2` and leaves `a`'s error counts empty.
  Apply `m2`'s tariffs to that winner's 20 input and 4 output tokens.
- Among the four `wrong_expected` items, only `agree` is flagged. Both
  targets pick `y` instead of expected `x` and one confidence is exactly
  `0.8`. The other items exercise disagreement (`y` versus `z`), confidence
  `0.75`, and a missing answer. The expected detection rate is `1/4`
  overall, `1/1` for `hard`, and `0/1` for each of the three exclusion tags.
- In `report.md`, check selected table rows against the same fixture
  expectations used for the summary. For example, at threshold `1` the
  row for `b` renders zero coverage as `0.00%` and `null` accuracy as `—`.

[Artifact assertions in `internal/report/report_test.go:24–185` at `d3e853a`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/d3e853aede17e96ac23d1263a053d276a1e9002b/internal/report/report_test.go#L24-L185).

Compare JSON counts, booleans and explicit `null` exactly. For decimal
assertions, allow an absolute difference of at most `1e-9`. Compare formatted
Markdown values such as `0.00%` and `—` as exact cell text.
[Comparison helpers in `internal/report/report_test.go:328–393` at `d3e853a`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/d3e853aede17e96ac23d1263a053d276a1e9002b/internal/report/report_test.go#L328-L393).

The historical review ran `go test -run TestWriteRunMetrics -count=1 -v ./internal/report`.
The command compiled, logged `=== RUN` for the test, and exited `1` with
`panic: not implemented` at `report.Write` (`report.go:21`). The panic
confirmed that execution reached the entry point. It occurred before any
artifact assertions ran, so the reviewer checked those assertions by source
inspection. The review record is
`plan/aaaaa-evaluador-pregunta-a-modelos-de-de/16.md:47–49`.

## Verifying artifact preservation on collision

```sh
go test -count=1 -v -run '^TestReportCollisionPreservesArtifacts$' ./internal/report
```

`TestReportCollisionPreservesArtifacts` uses the fixed run name `test-metrics`
and timestamp `20261220-120000`. It creates that destination under
`t.TempDir()` and seeds three distinct byte sequences in `answers.jsonl`,
`summary.json`, and `report.md`. It calls the real `report.Write` on the same
directory with synthetic outcomes that would produce different content.
The test requires `errors.Is(err, fs.ErrExist)`, then rereads all three files
and uses `bytes.Equal` to compare each with its original bytes.
[`internal/report/collision_test.go` at `00e2a80`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/00e2a803358511178939dba01e8c343fe17865f9/internal/report/collision_test.go#L13-L45).

The writer reserves every artifact name using exclusive creation (`O_EXCL`)
before writing any bytes. On error, cleanup removes only files created by
that call, preserving existing files at the destination.
[`internal/report/report.go:68–95` at `00e2a80`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/00e2a803358511178939dba01e8c343fe17865f9/internal/report/report.go#L68-L95).

The schema and metric definitions live in the metrics contract. The duration
note covers elapsed time at the runner-to-report boundary.
[Run metrics and outputs](../spec/metrics.md),
[pair duration](runner-report-pair-duration.md).
