---
name: runner-report-pair-duration
description: Consult this entry when mapping runner timing to answers.jsonl or reviewing latency on failed rows.
metadata:
  tipo: decision
commit: d04bb0f
last_sync: 2026-12-20T16:42:53Z
---

# Pair latency at the runner-to-report boundary

`runner.Outcome.Duration` is a `*time.Duration` for the entire item × target
pair. It covers every attempt in the chain, including retries and fallback,
and the waits between attempts. `nil` means the pair was unmeasured. A
pointer to `time.Duration(0)` means the measured duration was zero.
[Runner outcome and execution contract at `d04bb0f`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/d04bb0f82c48f8f01c4ae4f29bb5ab2cc4e85dec/internal/runner/runner.go#L25-L41).

`report.Input.Outcomes` carries each `runner.Outcome` to the report writer.
Set `latency_ms` in the corresponding `answers.jsonl` row to the measured
duration as a nonnegative integer in milliseconds, including `0` for a measured zero.
Encode `nil` as JSON `null`. Apply the same mapping to failed rows and
preserve the measurement when the outcome carries an error.
[Report input and writer contract at `d04bb0f`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/d04bb0f82c48f8f01c4ae4f29bb5ab2cc4e85dec/internal/report/report.go#L10-L20),
[row `latency_ms` at `d04bb0f`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/d04bb0f82c48f8f01c4ae4f29bb5ab2cc4e85dec/vault/spec/metrics.md#L34).

Each `attempts[]` entry has its own `latency_ms` for that single attempt,
with `null` when unmeasured. Summing attempt latencies can omit the waits
captured in the pair duration.
[Failed rows and attempt fields at `d04bb0f`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/d04bb0f82c48f8f01c4ae4f29bb5ab2cc4e85dec/vault/spec/metrics.md#L54-L70).

See the [metrics specification](../spec/metrics.md) for the full report schema.
