# decision-evaluator: project instructions

A Go command-line app that asks **decision models** (TypeSafe Jev, Google Gemini Decision 2
and Nimble on a local Ollama), with fallback lists, questions from a JSONL dataset, and
measures whether they answer correctly. It is developed with `ralph-loop` and `concilio`.

## Language

**Everything in this project is written in English**: code identifiers, comments, user-facing
strings, error messages, log lines, tests, TOML comments, datasets (contexts, questions,
options, levels, notes), README, vault documents and commit messages.

This applies even when a plan, an objective or a skill is written in Spanish: implement what
it asks, in English. In datasets, `noul` answers are `yes`/`no`, and tags are `easy`, `hard`,
`false_premise` and `wrong_expected`.

Objective `aaaaa` was written in Spanish before this rule. Its names map to:
`vault/spec/modelos-de-decision.md` → `vault/spec/decision-models.md`,
`vault/spec/metricas.md` → `vault/spec/metrics.md`,
`datasets/ejemplo-minimo.jsonl` → `datasets/minimal.jsonl`,
`datasets/ejemplo.jsonl` → `datasets/example.jsonl`,
tags `facil`/`dificil`/`premisa_falsa`/`expected_erroneo` → `easy`/`hard`/`false_premise`/`wrong_expected`,
`noul` expected `si` → `yes`, fallback lists `nube`/`privado`/`local-primero` → `cloud`/`private`/`local-first`.

## Repository layout

A single Go module (`github.com/juantomas/decision-evaluator`).

- `cmd/evaluator`: the binary (`config`, `dataset`, `run`).
- `internal/decision`: normalized contract, confidence, error classes, fallback (`Chain`) and fake provider.
- `internal/config`: loads and validates `decisions.toml` and `evaluation.toml`.
- `internal/dataset`: JSONL reading and validation.
- `internal/runner`, `internal/report`: execution and metrics.
- `internal/exitcode`: exit codes.
- `configs/`: the two TOML files. `datasets/`: JSONL files. `results/`: outputs, not versioned.
- `vault/`: project knowledge (`spec/`, `conocimiento/`, `interfaces/`, `planes/`).

## Working rules

- The spec rules: `vault/spec/decision-models.md` (catalog, contract, fallback) and
  `vault/spec/metrics.md` (outputs and metrics). If behaviour changes, update the spec in the same change.
- The binary's public surface (commands, flags, outputs) is documented in
  `vault/interfaces/evaluator.md`.
- One adapter per API (`typesafe-systemone`, `google-decisions`) inside `internal/decision`;
  the rest of the code does not know which provider is behind it. Nimble uses the TypeSafe
  adapter with a different `base_url`.
- **Secrets:** only `api_key_env` in TOML. The key is read when calling and never printed:
  not in logs, not in `answers.jsonl`, not in errors.
- **Never to the cloud unless configured:** a `local_only` list never calls a cloud provider;
  a list that mixes local and cloud requires `allow_cloud = true`.
- The fallback only triggers when a model **cannot answer**. A low-confidence answer is data, not a failure.
- Results never store the context sent, only the item id.
- Exit codes come from `internal/exitcode`, same table as ralph: `0 success`, `1 controlled`,
  `2 usage`, `4 config`, `5 environment`, `7 inconsistent`, `8 internal`. No numeric literals in `cmd/`.
- The plan is never committed: `plan/` is ignored. Whatever must last goes to `vault/conocimiento/`.
- Objectives for the concilio live in `vault/planes/objetivos/`.

## Canonical commands

- Build: `go build ./...`
- Static analysis: `go vet ./...`
- Tests: `go test ./...`. **No real network calls in `go test`**: use `decision.Fake` or `httptest`
  with recorded responses.
- Validate configuration: `go run ./cmd/evaluator config`
- Validate dataset: `go run ./cmd/evaluator dataset`
- Manual test with real models (opt-in, not part of the gates): export `TYPESAFE_API_KEY` and
  `GEMINI_API_KEY`, start Ollama with `nimble:9b-q4_K_M` and run `go run ./cmd/evaluator run`.

To close any task: `go build ./...`, `go vet ./...` and `go test ./...` green.

## With ralph and concilio

- Skills are read with `ralph-loop skills ralph [action]` and `concilio skills concilio [action]`.
- Default plan: `plan/plan.md`; tasks in `plan/plan/NN.md`. Phase 0 with `ralph-loop fase0`.
- `vault/meta/areas.toml` maps repository paths to vault areas.
