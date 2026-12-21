---
name: runner-contract-tests
description: Consult this entry when testing runner outcome order, fallback, terminal errors, or the per-pair retry budget.
metadata:
  tipo: metodologia
commit: 00e2a80
last_sync: 2026-12-21T06:14:21Z
---

# Runner contract tests

## Sequential fixture with `decision.Fake`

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

## Concurrent per-pair retry budget

1. Run the compiled `evaluator run -decisions catalog.toml -eval evaluation.toml`
   with one target backed by a local `httptest` provider and three valid dataset
   items in order `q1`, `q2`, `q3`. Give each item a distinct marker in its
   context so the handler can attribute requests to items. Set `run.concurrency = 2`,
   `run.timeout = "750ms"`, and `retries = 1` for the provider. Use the default
   retry backoff.
2. Under a mutex, count requests per item and increment the active-handler
   count on entry, record its peak, and decrement it on exit. Hold the first
   two requests at a barrier until both handlers have entered. Release both
   together and let subsequent requests pass through. Bound the barrier wait
   so a failure to dispatch both requests surfaces as a test failure. Return
   HTTP 429 with `Retry-After: 10` (10 seconds) for every request.
3. Require a peak of exactly two active handlers and exactly one request per
   item. Require exit code `1` and decode `answers.jsonl` in file order. It
   must contain exactly three failed rows with `item_id` values `q1`, `q2`,
   `q3`, each with a populated `terminal_error_class` and a null `model`.

Each pair starts its 750 ms timeout after acquiring a runner slot. `q3`
receives its own budget when a slot opens. The chain waits for the permitted
retry under that same context, so the deadline expires during the 10-second
wait and no retry request reaches the provider. The runner assigns each pair
its output position before launching it.
[`runner.Execute` and `executePair` at `00e2a80`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/00e2a803358511178939dba01e8c343fe17865f9/internal/runner/runner.go#L43-L90),
[`decision.Chain.Decide` at `00e2a80`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/00e2a803358511178939dba01e8c343fe17865f9/internal/decision/client.go#L68-L115).
The judge recorded the peak, request counts, exit code, and row order in
`plan/aaaaa-evaluador-pregunta-a-modelos-de-de/21.md:56–57`.

See the [decision model contract](../spec/decision-models.md) for fallback
and error policy and the [CLI contract test methodology](evaluator-cli-contract-tests.md)
for binary-level fixtures and artifact checks.
