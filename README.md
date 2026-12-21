# decision-evaluator

A Go command-line app that asks **decision models** (Google Gemini Decision 2, TypeSafe Jev,
Nimble on a local Ollama, or any other model that speaks one of the supported APIs) closed
questions about a context, and measures whether they answer correctly.

- Local and remote models, configured by the user in TOML.
- Fallback lists: if a provider is down, overloaded or cannot fit the request, the next
  model in the list answers.
- A very simple JSONL dataset: context, question, expected answer.
- A report that compares models: accuracy, accuracy per confidence threshold, calibration,
  latency, cost and fallback rate.

Decision models do not generate text: they return typed answers with probabilities.
Three question kinds are supported by every provider:

| Kind | Question | Answer |
|---|---|---|
| `noul` | Does a condition hold? | P(yes), 0 to 1 |
| `choice` | Which of these options? | Winning option and the probability of each |
| `score` | Where on this ordered scale? | Fractional value and the probability of each level |

## Models

| Catalog key | Provider | API | Where |
|---|---|---|---|
| `jev` | TypeSafe | `typesafe-systemone` | cloud |
| `gemini-decision` | Google | `google-decisions` | cloud |
| `nimble` | Ollama | `typesafe-systemone` on `localhost:11434` | local |

## Configuration

Two TOML files:

- [`configs/decisions.toml`](configs/decisions.toml): providers (how to talk to each API),
  models (what is used) and fallback lists (order of preference).
- [`configs/evaluation.toml`](configs/evaluation.toml): which dataset runs against which
  models or lists, and how answers are scored.

API keys never go in the files: `api_key_env` names the environment variable that holds
the key. The key is read when calling and never printed.

```sh
export TYPESAFE_API_KEY=...
export GEMINI_API_KEY=...
ollama serve &                 # Ollama >= 0.35
ollama pull nimble:9b-q4_K_M
```

### Fallback

The fallback works per full call: all the questions of one item are answered by the same model.

| Error class | What happens |
|---|---|
| `rate_limit`, `overloaded`, `network` | Retry on the same model with backoff (honours `retry-after`), then the next model |
| `context`, `model_missing` | Next model, no retry |
| `invalid`, `auth`, `safety` | Stop: another model would not fix it |

A low-confidence answer does **not** trigger the fallback: it is data for the report.
A `local_only` list never calls a cloud provider; a list mixing local and cloud models
requires `allow_cloud = true`.

## Dataset

One JSON object per line:

```json
{"id":"ticket-1","context":"The customer writes: 'I was charged twice'.","question":{"kind":"choice","instructions":"Which department handles the ticket?","options":[{"id":"billing"},{"id":"tech_support"},{"id":"sales"}]},"expected":"billing","tags":["easy"]}
```

`expected` is `yes`/`no` for `noul`, an option id for `choice` and a level name for `score`.

## Usage

```sh
go build -o evaluator ./cmd/evaluator
./evaluator config
./evaluator dataset
./evaluator check private
./evaluator check
./evaluator run
./evaluator run -decisions catalog.toml -eval evaluation.toml
```

Pass `-decisions` to select a catalog (default `configs/decisions.toml`)
and `-eval` to select an evaluation (default `configs/evaluation.toml`).
With an explicit `check [target]`, place the flags before the target.

### Check provider availability

`check [target]` resolves the given model or fallback list directly from the
catalog. Without a target, it resolves the names in the evaluation's
`targets` list. It probes each selected model independently with a small
`noul` question. Each retry stays on that model. Stdout shows the outcome and
latency, plus the provider-reported version and token counts when available.
The probe makes no writes to `results/`.

| Exit code | Meaning |
|---|---|
| `0` | All selected models answered. |
| `1` | At least one model failed to answer after its permitted attempts. |
| `2` | Incorrect command usage. |
| `4` | Invalid configuration or unknown target. |
| `5` | Incomplete environment, such as a missing API key variable. |

### Run an evaluation

`run` sends the JSONL dataset to each configured target. A target processes up
to `run.concurrency` items at once (default `4`). Each pair gets
`run.timeout` (default `2m`) from the start of its work, including retry delays
and fallback.

Runs with exit code `0` or `1` write to
`<run.output_dir>/<run.name>/<YYYYMMDD-HHMMSS>/`. The output root defaults to
`results`.

- `answers.jsonl` records one normalized result and attempt trace per item
  and target, including failures.
- `summary.json` records effective settings and metrics by target and tag.
- `report.md` presents the metrics as comparison tables.

The files omit context, instructions, notes, headers, API keys, and free-text
errors. Stdout and stderr omit API key values. A timestamp collision preserves
the existing bundle.

| Exit code | Meaning |
|---|---|
| `0` | Every item and target pair received an answer. |
| `1` | At least one pair received no answer, including HTTP authentication rejections. |
| `2` | Incorrect command usage. |
| `4` | Invalid configuration or dataset, including a missing required `api_key_env` declaration. |
| `5` | The environment prevented execution or writing results, for example an unset API key variable or an unusable output directory. |

`run` checks the selected providers' credentials before sending requests and
names any missing variable in the diagnostic. See the [CLI reference](vault/interfaces/evaluator.md)
and [metrics specification](vault/spec/metrics.md).

## Layout

```
cmd/evaluator/        CLI
internal/config/      loading and validation of decisions.toml and evaluation.toml
internal/decision/    contract, confidence, error classes, fallback (Chain), adapters
internal/dataset/     JSONL reading and validation
internal/runner/      dataset execution
internal/report/      metrics and comparison
internal/exitcode/    exit codes
configs/              TOML files
datasets/             JSONL datasets
results/              run outputs (ignored by git)
vault/                spec, interfaces, knowledge and objectives (ralph/concilio)
```

## Development

```sh
go build ./... && go vet ./... && go test ./...
```

`go test` never calls a real model: tests use `decision.Fake` or `httptest`.
