# Public interface of `evaluator`

| Command | What it does | Output | Exit |
|---|---|---|---|
| `evaluator config [-decisions F] [-eval F]` | Validates both TOML files and shows each resolved target | stdout | 0, 4 |
| `evaluator dataset [-eval F]` | Validates the JSONL at `run.dataset` | stdout | 0, 4 |
| `evaluator run [-decisions F] [-eval F]` | Runs the JSONL dataset against each configured target | `results/<run.name>/<YYYYMMDD-HHMMSS>/` by default | 0, 1, 4, 5 |

Defaults: `-decisions configs/decisions.toml`, `-eval configs/evaluation.toml`.

## `evaluator run`

`-decisions` selects the provider, model, and fallback list catalog. `-eval` selects
the evaluation configuration, including the JSONL file at `run.dataset` and the
targets to evaluate. Each target is a single model or an ordered fallback list.

Each target processes up to `run.concurrency` items in parallel (default `4`).
`run.timeout` caps the total time per item for that target, including retries and
fallback attempts (default `2m`).

`run.output_dir` defaults to `results`. The run writes these files under
`results/<run.name>/<YYYYMMDD-HHMMSS>/` when using that default.

- `answers.jsonl` stores one line per item × target with the normalized answer,
  its distribution and confidence, whether it was correct, the model that
  answered, and the attempt trace. It identifies the item by ID and omits the
  context sent to the model.
- `summary.json` contains metrics per target and per tag.
- `report.md` presents metrics in Markdown tables for comparison.

| Exit code | Meaning |
|---|---|
| `0` | The evaluation completed successfully. |
| `1` | The evaluation finished with at least one item that received no answer from any model in its target. |
| `4` | The configuration is invalid. |
| `5` | The environment is incomplete, for example when an environment variable named by `api_key_env` is missing. |
