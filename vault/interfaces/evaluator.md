# Public interface of `evaluator`

| Command | What it does | Output | Exit |
|---|---|---|---|
| `evaluator config [-decisions F] [-eval F]` | Validates both TOML files and shows each resolved target | stdout | 0, 4 |
| `evaluator dataset [-eval F]` | Validates the JSONL at `run.dataset` | stdout | 0, 4 |
| `evaluator check [-decisions F] [-eval F] [target]` | Probes each selected model before `run`. Resolves an explicit target as a model or list in the `decisions.toml` catalog. With no argument, selects the names in `evaluation.toml`'s `targets` and resolves them in the same catalog. | stdout, one line per model | Future contract (`0`, `1`, `2`, `4`, `5`). Planned stub (`8` for a valid selection). |
| `evaluator run [-decisions F] [-eval F]` | Runs the JSONL dataset against each configured target | `results/<run.name>/<YYYYMMDD-HHMMSS>/` by default | 0, 1, 4, 5 |

Defaults: `-decisions configs/decisions.toml`, `-eval configs/evaluation.toml`.

## `evaluator check [-decisions F] [-eval F] [target]`

An explicit `target` resolves to a model or a list in the `decisions.toml`
catalog. With no argument, `check` selects the names in `evaluation.toml`'s
`targets` and resolves each name in that same catalog. The shipped catalog
defines `private` as a valid explicit target. It is a `local_only` list with
`nimble` as its sole model. The default `targets` include `nimble` and omit
`private`.

Under the future contract, `check` uses a minimal, independent `noul` probe for
each selected model to verify that it responds before `run`. The `local_only`
policy prevents cloud calls. Each permitted retry stays on the same model, with
no fallback. `check` neither creates nor modifies files in `results/`.

When a provider requires an API key, the adapter reads it at call time from the
environment variable named by `api_key_env` and keeps the value secret.

Stdout contains one line per model with the model's catalog key, provider and
model identifier, the version when reported by the provider, latency, input
and output token counts, and the outcome (`ok` or the error class). Token counts
come from the provider's usage report when available.

| Exit code | Meaning under the future contract |
|---|---|
| `0` | All selected models responded. |
| `1` | At least one model failed to respond after the permitted attempts. |
| `2` | Incorrect command usage. |
| `4` | Invalid configuration or unknown target. |
| `5` | Incomplete environment, for example when a variable named by `api_key_env` is missing. |

The planned CLI skeleton resolves the configuration and target selection,
then returns `8` when a valid selection reaches the stub. The current CLI
returns `2` for `check` as an unknown command.

For example, invoking `./evaluator check nimble` with the compiled binary under
the future contract would produce this single stdout line and exit with `0`.

```text
nimble ollama-local/nimble:9b-q4_K_M ok version=nimble:9b-q4_K_M latency=860ms input_tokens=95 output_tokens=1
```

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
  answered, and the attempt trace. It identifies the item by ID, for example
  `item-01`.
- `summary.json` contains metrics per target and per tag.
- `report.md` presents metrics in Markdown tables for comparison.

Run outputs omit the context sent to the model and all API key values. Logs
and error messages also omit API key values.

If a required API key is unavailable because the environment variable named
by `api_key_env` is unset or empty, `run` fails with exit code `5`. The error
identifies the variable by name, for example
`missing environment variable GEMINI_API_KEY`.

| Exit code | Meaning |
|---|---|
| `0` | The evaluation completed successfully. |
| `1` | The evaluation finished with at least one item that received no answer from any model in its target. |
| `4` | The configuration is invalid. |
| `5` | The environment is incomplete, for example when an environment variable named by `api_key_env` is missing. |
