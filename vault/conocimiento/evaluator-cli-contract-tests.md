---
name: evaluator-cli-contract-tests
description: Consult this entry when adding black-box evaluator tests or diagnosing their failures.
metadata:
  tipo: metodologia
---

# Black-box tests for the evaluator CLI

Build the real CLI once per suite invocation in `TestMain` with
`go build -o <temporary-binary> .`. Reuse that executable for every case and
remove its build directory when the suite returns. Give each case its own
`t.TempDir()` and set `cmd.Dir` to it so relative paths resolve against the
fixtures for that case. Write a minimal catalog and evaluation TOML and add
the smallest JSONL dataset the case needs. Put the TOML fixtures at
`configs/decisions.toml` and `configs/evaluation.toml` when exercising defaults.
For explicit paths, the single-item `run` case writes `catalog.toml`,
`smoke.toml`, and one JSONL row, then passes `-decisions` and `-eval` to the
binary. [Suite and process harness at `3d53319`, lines 39–110](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/3d53319d97ea6492894474cd172d689f1545abd6/cmd/evaluator/contract_test.go#L39-L110),
[fixture writers and default paths, lines 112–175](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/3d53319d97ea6492894474cd172d689f1545abd6/cmd/evaluator/contract_test.go#L112-L175),
[single-item run, lines 330–343](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/3d53319d97ea6492894474cd172d689f1545abd6/cmd/evaluator/contract_test.go#L330-L343).

Set the provider URL in the catalog to the case's loopback `httptest` server.
Return deterministic response bodies and status codes from the handler, and
register server cleanup with `t.Cleanup`. The catalog names a dedicated
environment variable through `api_key_env`. Filter that variable out of
`cmd.Environ()` for every invocation, then append the dummy value to `cmd.Env`
only for cases that need a credential. The parent environment stays untouched,
and a missing-key case works even if the parent already defines the variable.
The fixture checks the dummy bearer credential, and the process helper checks
both output streams for accidental disclosure.
[Child environment and output checks at `3d53319`, lines 72–103](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/3d53319d97ea6492894474cd172d689f1545abd6/cmd/evaluator/contract_test.go#L72-L103),
[loopback fixture, lines 251–309](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/3d53319d97ea6492894474cd172d689f1545abd6/cmd/evaluator/contract_test.go#L251-L309).

Capture stdout and stderr in separate buffers and record the CLI exit code
independently. A build error stops the suite before the cases run. A failure
to start the executable, a signal termination, or a timeout fails the case
with a `contract setup` diagnostic. The harness gives the build two minutes
and each CLI invocation 15 seconds. When the CLI exits normally, pass its
status to the case even if it is nonzero. A code mismatch in `requireCode`
reports the actual and expected codes along with both captured streams.
[Build, invocation, and code assertion at `3d53319`, lines 39–110](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/3d53319d97ea6492894474cd172d689f1545abd6/cmd/evaluator/contract_test.go#L39-L110).

## Identifying the historical skeleton failure

The review ran `TestEvaluatorRunSuccess`, `TestEvaluatorCheckSuccess`, and
`TestEvaluatorCheckRetryExhausted` separately with `go test ./cmd/evaluator`
using an anchored `-run` filter, `-count=1`, and `-v`. Each named test ran
and its outer `go test` command exited with status `1`. The CLI itself exited
with status `8` and printed `not implemented` to stderr. The assertions were
`run exit code: got 8, want 0`, `check exit code: got 8, want 0`, and
`check exit code: got 8, want 1`, respectively. The assertion and captured
stderr together showed that the test reached the skeleton stub.
[Stub at `3d53319`, lines 122–125](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/3d53319d97ea6492894474cd172d689f1545abd6/cmd/evaluator/main.go#L122-L125).
The local review record is `plan/aaaaa-evaluador-pregunta-a-modelos-de-de/13.md:49–51`.

For selection and probe behavior, see the [existing `evaluator check` reference](evaluator-check-selection.md).
