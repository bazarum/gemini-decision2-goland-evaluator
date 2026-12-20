# Run metrics and outputs

`evaluator run` writes to `results/<run.name>/<YYYYMMDD-HHMMSS>/`:

- `answers.jsonl`: one line per item × target with the normalized answer, the
  distribution, the confidence, whether it was correct, the model that answered and the
  attempt trace. It does not store the context sent, only the item id.
- `summary.json`: the metrics below, per target and per tag.
- `report.md`: tables to read and compare.

## Per target

| Metric | Definition |
|---|---|
| Accuracy | correct / answered items |
| Accuracy and coverage per threshold | for each `thresholds[i]`: % of items with confidence ≥ threshold and their accuracy |
| Brier | noul and choice: mean of (p − y)²; measures calibration |
| Score error | mean of \|value − expected level\| |
| Latency | p50 and p95 per call |
| Tokens and cost | input/output tokens × price from `decisions.toml` |
| Fallback | % of items answered by a model other than the first, and which one |
| Errors | items with no answer, per error class |

## Trap cases

- `false_premise`: correct if the model picks the option that rejects the premise.
- `wrong_expected`: `expected` is wrong on purpose. An item is flagged **suspicious** when
  every target agrees, against `expected`, with confidence ≥ 0.8. The report measures what
  fraction of `wrong_expected` items is detected that way.
