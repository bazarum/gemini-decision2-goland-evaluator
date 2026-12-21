---
name: example-dataset-validation
description: Consult this entry when validating the active example dataset and reviewing its trap cases.
metadata:
  tipo: metodologia
---

# Validating the example dataset

When validating the configured example dataset after changes to
`datasets/example.jsonl` or `[run].dataset` in `configs/evaluation.toml`,
run `python3 scripts/verify-example-dataset.py` from the repository root.
Use it for the CLI check and item counts. It runs
`go run ./cmd/evaluator dataset` and requires a successful exit and the
output `datasets/example.jsonl: 12 valid items`. The loader checks item ID
uniqueness and whether each `expected` value is allowed for its question
kind, among other structural checks.
[Verifier](../../scripts/verify-example-dataset.py),
[Configuration, lines 7–9](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/21bd83b88aac60fae6810206e83b276425f0e824/configs/evaluation.toml#L7-L9),
[CLI, lines 64–71](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/21bd83b88aac60fae6810206e83b276425f0e824/cmd/evaluator/main.go#L64-L71),
[Loader, lines 31–105](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/21bd83b88aac60fae6810206e83b276425f0e824/internal/dataset/dataset.go#L31-L105).

The verifier also requires nonempty notes, four items of each kind, and at
least two distinct items for each allowed tag. It counts each tag once per
item. The example dataset at `21bd83b` has four items each of `noul`,
`choice`, and `score`. Six items carry `easy`, five carry `hard`, two carry
`false_premise`, and two carry `wrong_expected`. These counts match the
approved review in
`plan/aaaaa-evaluador-pregunta-a-modelos-de-de/11.md:44–45`.
[Example dataset at `21bd83b`, lines 1–12](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/21bd83b88aac60fae6810206e83b276425f0e824/datasets/example.jsonl#L1-L12).

For the semantic review, answer each question from its `context` and compare
that answer with `expected` and the reasoning in `note`. For `false_premise`,
read the description of the expected choice to confirm it explicitly rejects
the question's premise. For `wrong_expected`, confirm that the recorded value
is valid for the kind and that the context and note support a different answer.

| Item | Kind | Tag | Recorded `expected` | What the context and note establish |
| --- | --- | --- | --- | --- |
| `workshop-cancellation` | `choice` | `false_premise` | `not_canceled` | The option explicitly rejects the assumed cancellation. The attendance record confirms the workshop took place as scheduled. |
| `museum-relocation` | `choice` | `false_premise` | `not_moved` | The option explicitly rejects the assumed move. Only the paintings moved. The sculptures stayed in the central hall. |
| `invoice-paid` | `noul` | `wrong_expected` | `no`, a valid `noul` value | The note justifies `yes` because the ledger records full payment and a zero balance. |
| `shipment-delay` | `score` | `wrong_expected` | `minor`, a declared level | The note justifies `major` because the truck departed 90 minutes late, above the 60-minute cutoff. |

Consult the project conventions for dataset wording and labels and the
metrics specification for how evaluation calculates trap-case results.
[Language and dataset conventions](../../CLAUDE.md#language),
[Trap-case metrics](../spec/metrics.md#trap-cases).
