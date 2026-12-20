---
name: evaluator-check-selection
description: Consult this entry when implementing or reviewing target selection and per-model probes for evaluator check.
metadata:
  tipo: referencia
commit: d04bb0f
last_sync: 2026-12-20T16:42:26Z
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

From the repository root, set `tmp` to a temporary directory and build with
`go build -o "$tmp/evaluator" ./cmd/evaluator`. Invoke the resulting binary
directly for each case, redirect stderr to `"$tmp/stderr"`, and save the
process status with `status=$?` immediately after each invocation. The
accepted cases were `check`, `check jev`, `check target-inexistente`, and
`check jev nimble`, with statuses `8`, `8`, `4`, and `2` respectively. For
each valid selection, run `grep -Fxq 'not implemented' "$tmp/stderr"` on its
captured stderr to match the full line. Task 09 acceptance record,
`plan/aaaaa-evaluador-pregunta-a-modelos-de-de/09.md`, lines 55–56.

See [decision target wiring](decision-target-wiring.md) for adapter construction
and credentials, and [metrics example verification](metrics-example-verification.md)
for independent recomputation.
