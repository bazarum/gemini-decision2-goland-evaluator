# Public interface of `evaluator`

| Command | What it does | Output | Exit codes |
|---|---|---|---|
| `evaluator config [-decisions F] [-eval F]` | Validates both TOML files and shows each resolved target | stdout | 0, 2, 4 |
| `evaluator dataset [-decisions F] [-eval F]` | Validates the JSONL at `run.dataset` | stdout | 0, 2, 4 |
| `evaluator check [-decisions F] [-eval F] [target]` | Probes each selected model independently | stdout, one line per probe | 0, 1, 2, 4, 5 |
| `evaluator run [-decisions F] [-eval F]` | Runs the JSONL dataset against each configured target | `<run.output_dir>/<run.name>/<YYYYMMDD-HHMMSS>/` | 0, 1, 2, 4, 5 |

`-decisions` selects the provider, model, and fallback catalog and defaults to
`configs/decisions.toml`. `-eval` selects the evaluation TOML and defaults to
`configs/evaluation.toml`. Pass flags before the optional `check` target.
Use `evaluator --help` to list commands and flags.

## `evaluator check [target]`

An explicit target resolves a model or list directly in the catalog. With no
argument, `check` resolves the evaluation TOML's `targets` in that same
catalog. For example, the shipped catalog defines `private` as a local-only
list with `nimble` as its sole model.

```sh
evaluator check private
evaluator check -decisions catalog.toml -eval evaluation.toml
```

`check` asks each selected model a minimal `noul` question. Each model has its
own probe and retries. Retries stay on the model being probed. The check
respects the catalog's local and cloud policy and makes no writes to
`results/`.

Each stdout line gives the model's catalog key, provider and configured model
ID, the outcome (`ok` or an error class), and latency. A successful probe also
prints the provider-reported version and each token count when available.

```text
nimble ollama-local/nimble:9b-q4_K_M ok version=nimble:9b-q4_K_M latency=860ms input_tokens=95 output_tokens=1
```

| Exit code | Meaning |
|---|---|
| `0` | All selected models answered. |
| `1` | At least one model failed to answer after its permitted attempts. |
| `2` | Incorrect command usage. |
| `4` | Invalid configuration or unknown target. |
| `5` | Incomplete environment, for example an unset or empty API key variable. |

## `evaluator run`

```sh
evaluator run
evaluator run -decisions catalog.toml -eval evaluation.toml
```

The evaluation reads `run.dataset` and processes targets in configuration
order. Each target is a single model or an ordered fallback list.
Up to `run.concurrency` items run in parallel per target (default `4`).
`run.timeout` caps the time from when each item starts on a target and includes
attempts, retry delays, and fallback (default `2m`). Answers of any confidence
complete the pair.

The output root defaults to `results`. Runs that exit with `0` or `1` write
the following files under `<run.output_dir>/<run.name>/<YYYYMMDD-HHMMSS>/`.

- `answers.jsonl` contains one row per item and target, ordered by target
  and then dataset position. It includes the normalized answer and
  correctness or the terminal error class, plus the ordered attempt trace.
- `summary.json` records effective scoring, routing, and pricing settings
  along with metrics by target and tag.
- `report.md` renders the summary as comparison tables.

The artifacts omit item context, instructions, notes, headers, API keys, and
free-text error messages. Stdout and stderr omit API key values. If a bundle
already exists at the chosen timestamp, `run` exits with `5` and preserves it.
See the [metrics specification](../spec/metrics.md) for the artifact schema and
formulas.

Before sending requests, `run` checks credentials for the selected providers.
A required but undeclared `api_key_env` is a configuration error. If a declared
variable is unset or empty, the diagnostic names the variable, for example
`missing environment variable GEMINI_API_KEY`. An HTTP authentication rejection
is an `auth` failure for the affected pair.

| Exit code | Meaning |
|---|---|
| `0` | Every item and target pair received an answer. |
| `1` | At least one item and target pair received no answer. |
| `2` | Incorrect command usage. |
| `4` | Invalid configuration or dataset, including a missing required `api_key_env` declaration. |
| `5` | The environment prevented execution or writing the artifacts. |
