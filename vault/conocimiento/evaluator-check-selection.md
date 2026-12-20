---
name: evaluator-check-selection
description: Consult this entry when implementing or reviewing target selection and per-model probes for evaluator check.
metadata:
  tipo: referencia
commit: 3d53319
last_sync: 2026-12-20T17:06:25Z
---

# Target selection for `evaluator check`

An explicit `target` is a model key or a list key from `decisions.toml`.
`Decisions.Resolve` resolves a model key to one model and expands a list key
to its member models. When the argument is omitted, take the names from
`evaluation.toml`'s `targets` and resolve each through the same
`Decisions.Resolve` method. `LoadEvaluation` already uses that method to
validate every configured target. [Catalog resolver](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/b9a7833a1636c0632255cb5150ff3cdee0db5354/internal/config/decisions.go),
[evaluation loader](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/b9a7833a1636c0632255cb5150ff3cdee0db5354/internal/config/evaluation.go).

Review `evaluator check private` independently of `evaluator check` with no
argument. The shipped catalog defines `private` as a `local_only` list whose
sole member is `nimble`. The shipped evaluation includes `nimble` in
`targets` and omits `private`. A check of the defaults can therefore reach
Nimble without exercising explicit list selection or the list's local-only
policy. The explicit case must accept `private` directly from the catalog
and select only Nimble. [Shipped catalog](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/b9a7833a1636c0632255cb5150ff3cdee0db5354/configs/decisions.toml),
[shipped evaluation](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/b9a7833a1636c0632255cb5150ff3cdee0db5354/configs/evaluation.toml).

## Probe boundary

Under the probe contract, send a minimal, independent `noul` probe to each
selected model to verify it responds before `run`. Every permitted retry
uses the same model, with no fallback. Enforce `local_only` before sending
any calls for that selection. Catalog validation rejects cloud members in a
local-only list using each member's provider `local` flag. Emit one stdout
line per model with its outcome. The command leaves run artifacts untouched,
creates no files in `results/`, and performs no metrics recomputation.
[Public interface at `b9a7833`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/b9a7833a1636c0632255cb5150ff3cdee0db5354/vault/interfaces/evaluator.md#evaluator-check--decisions-f--eval-f-target),
[catalog validation](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/b9a7833a1636c0632255cb5150ff3cdee0db5354/internal/config/decisions.go).

Use the [public interface](../interfaces/evaluator.md#evaluator-check--decisions-f--eval-f-target)
for the exact stdout fields, exit codes, and Nimble example.

## Black-box probe assertions

Give the two HTTP fixture models distinct response telemetry.
`fixture-alpha` returns version `fixture-alpha-v2` with 31 input tokens and
2 output tokens. `fixture-beta` returns `fixture-beta-v5` with 47 input
tokens and 3 output tokens. Decode each request body and record the model
ID and questions in request order. Assert exactly one question of type
`noul` in each recorded body, including both attempts that receive HTTP
429. The successful case compares sorted model IDs to require exactly one
request per fixture model. [HTTP fixture and body assertions at `3d53319`, lines 246–328](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/3d53319d97ea6492894474cd172d689f1545abd6/cmd/evaluator/contract_test.go#L246-L328),
[probe cases, lines 441–472](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/3d53319d97ea6492894474cd172d689f1545abd6/cmd/evaluator/contract_test.go#L441-L472).

The success case expects exit code `0` and exactly two stdout lines, one
for each model. Match each line by its model key and provider/model ID.
For each `ok` line, require the version and both token counts from that
model's own response, and parse `latency` as a nonnegative Go duration.
In the rate-limit case, alpha receives HTTP 429 on both attempts and beta
answers. Compare the trace in its recorded order to
`fixture-alpha, fixture-alpha, fixture-beta`. Expect exit code `1` and one
stdout line per model, with `rate_limit` for alpha and `ok` plus beta's
response telemetry and valid latency for beta.
[Probe cases at `3d53319`, lines 441–472](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/3d53319d97ea6492894474cd172d689f1545abd6/cmd/evaluator/contract_test.go#L441-L472),
[stdout and filesystem assertions, lines 534–619](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/3d53319d97ea6492894474cd172d689f1545abd6/cmd/evaluator/contract_test.go#L534-L619).

In the success case, start without `results/` and assert during cleanup
that it is still absent. In the rate-limit case, seed
`results/existing.txt` with known contents and a fixed modification time.
After the command, require it to remain the sole entry in `results/` and
verify that it is still a regular file with the same contents and
modification time. [Probe cases at `3d53319`, lines 441–472](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/3d53319d97ea6492894474cd172d689f1545abd6/cmd/evaluator/contract_test.go#L441-L472),
[filesystem assertions, lines 585–619](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/3d53319d97ea6492894474cd172d689f1545abd6/cmd/evaluator/contract_test.go#L585-L619).

## Selection-only skeleton baseline at `d04bb0f`

With one positional argument, `check` loads the catalog and resolves the
explicit model or list before loading any evaluation configuration. With
the argument omitted, it loads the evaluation and resolves its configured
targets. A valid selection reaches the stub, which writes `not implemented`
to stderr and exits with `Internal` (`8`). A configuration load or target
resolution failure exits with `Config` (`4`). More than one positional
argument exits with `Usage` (`2`) before loading configuration. These are
the skeleton baseline exit codes. [CLI dispatch and configuration loading](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/d04bb0f82c48f8f01c4ae4f29bb5ab2cc4e85dec/cmd/evaluator/main.go#L23-L52),
[target resolution](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/d04bb0f82c48f8f01c4ae4f29bb5ab2cc4e85dec/cmd/evaluator/main.go#L72-L89),
[stub](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/d04bb0f82c48f8f01c4ae4f29bb5ab2cc4e85dec/cmd/evaluator/main.go#L122-L125),
[exit code definitions](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/d04bb0f82c48f8f01c4ae4f29bb5ab2cc4e85dec/internal/exitcode/exitcode.go#L6-L14).

While the selection-only skeleton is in place, run
`go run ./scripts/verify-check-skeleton.go` from the repository root to verify
the historical behavior at `d04bb0f`. The verifier builds the evaluator and
checks exit statuses `8`, `8`, `4`, and `2` for `check`, `check jev`,
`check target-inexistente`, and `check jev nimble`, respectively. It also
checks for the full `not implemented` line on stderr in the two valid cases.

See [decision target wiring](decision-target-wiring.md) for adapter construction
and credentials, and [metrics example verification](metrics-example-verification.md)
for independent recomputation.
