---
name: runner-contract-tests
description: Consult this entry when testing runner outcome order, fallback, or terminal errors with in-memory providers.
metadata:
  tipo: metodologia
commit: d3e853a
last_sync: 2026-12-20T17:26:29Z
---

# Runner contract tests with `decision.Fake`

`TestExecuteFallbackAndTerminalError` calls `runner.Execute` with real
`decision.Chain` instances backed by `decision.Fake`. Set concurrency to `1`
so each fake's scripted first-call error and subsequent response land on the
intended items. Pass targets `z-chain`, `a-chain` and items `z-item`, `a-item`
in that order. Both axes start with `z` so alphabetical sorting changes the
result. Compare outcomes by index to verify one row per target–item pair,
grouped by target in input order, with items in input order within each target.

| Target | Item | Winning model | Ordered attempt trace `(model, try, class)` |
| --- | --- | --- | --- |
| `z-chain` | `z-item` | `backup` | (`primary`, `0`, `model_missing`), (`backup`, `0`, empty) |
| `z-chain` | `a-item` | `primary` | (`primary`, `0`, empty) |
| `a-chain` | `z-item` | Empty | (`guarded`, `0`, `safety`) |
| `a-chain` | `a-item` | `guarded` | (`guarded`, `0`, empty) |

On the first `z-chain` item, `model_missing` advances directly to `backup`.
On the next item, `primary` returns a valid answer with confidence `0.51`.
The test checks that the answer is present and its confidence matches within
`1e-9`. The single attempt and the final `backup.Calls == 1` check establish
that the valid low-confidence answer ends the chain.

On the first `a-chain` item, the test uses `errors.Is` to check that the row
preserves the scripted `safety` error. It expects a nil run-level error and
`guardedBackup.Calls == 0`. The next row records a successful response from
`guarded`, showing that the terminal error ends the chain for that item and
execution continues with the next item.
[Fixture and assertions in `internal/runner/runner_test.go:15–89` at `d3e853a`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/d3e853aede17e96ac23d1263a053d276a1e9002b/internal/runner/runner_test.go#L15-L89).

## Historical red run

The review ran `go test -run TestExecuteFallbackAndTerminalError -count=1 -v ./internal/runner`.
The command compiled, logged `=== RUN` for the named test and exited `1`
with `panic: not implemented` at `runner.Execute` (`runner.go:42`). The
execution confirmed that the test reached the entry point. The reviewer
verified the outcome assertions by inspecting the test source because the
panic occurred before those assertions could run. The local review record is
`plan/aaaaa-evaluador-pregunta-a-modelos-de-de/16.md:47–49`.

See the [decision model contract](../spec/decision-models.md) for fallback
and error policy and the [CLI contract test methodology](evaluator-cli-contract-tests.md)
for binary-level fixtures and artifact checks.
