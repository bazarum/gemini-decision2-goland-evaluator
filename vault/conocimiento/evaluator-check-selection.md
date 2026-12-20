---
name: evaluator-check-selection
description: Consult this entry when implementing or reviewing target selection and per-model probes for evaluator check.
metadata:
  tipo: referencia
commit: b9a7833
last_sync: 2026-12-20T16:37:06Z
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
for the exact stdout fields, exit codes, and Nimble example. The planned
skeleton would resolve the configuration and selection, then return `8` when
a valid selection reaches the stub. With valid configuration at `b9a7833`,
the CLI treats `check` as an unknown command and returns `Usage` (`2`).
[CLI dispatch](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/b9a7833a1636c0632255cb5150ff3cdee0db5354/cmd/evaluator/main.go),
[exit code definitions](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/b9a7833a1636c0632255cb5150ff3cdee0db5354/internal/exitcode/exitcode.go).

See [decision target wiring](decision-target-wiring.md) for adapter construction
and credentials, and [metrics example verification](metrics-example-verification.md)
for independent recomputation.
