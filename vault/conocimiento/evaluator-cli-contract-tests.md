---
name: evaluator-cli-contract-tests
description: Consult this entry when adding black-box evaluator tests or diagnosing their failures.
metadata:
  tipo: metodologia
commit: 00e2a80
last_sync: 2026-12-21T06:15:40Z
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

## List policy and fallback in `run`

Point the local TypeSafe and cloud Google entries at separate loopback servers.
Set `retries = 0` for both providers so each attempted model makes one request.
Both handlers append the model name to a shared, mutex-protected request log.
Assert the full sequence after the child exits to check counts and order together.
[Request log and provider settings at `71e6285`, lines 148–208](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/71e628567e27df7699f09e15c8ccb9cc02b736e3/cmd/evaluator/fallback_e2e_test.go#L148-L208).

- `TestRunLocalOnlyExhausted` sets `local_only = true` and lists only `local`.
  The Google entry has a working fixture and its own dummy key in the child
  environment. The local HTTP 529 exhausts the list. The test expects exit `1`,
  one `local` request and zero Google requests, and a single failed row in
  `answers.jsonl` with `terminal_error_class: overloaded` and one local attempt
  with outcome `error` and class `overloaded`.
  [Private list assertions at `71e6285`, lines 59–80](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/71e628567e27df7699f09e15c8ccb9cc02b736e3/cmd/evaluator/fallback_e2e_test.go#L59-L80),
  [failed row assertions, lines 328–337](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/71e628567e27df7699f09e15c8ccb9cc02b736e3/cmd/evaluator/fallback_e2e_test.go#L328-L337).
- `TestRunHTTP529Fallback` sets `allow_cloud = true` and lists `local` before
  `google`. The local server returns 529 and Google returns a valid `noul`
  response. The test expects exit `0` and exactly one request to each server in
  that order. The single `answers.jsonl` row names `google` as the winner with
  `fallback: true` and records two attempts in request order, first `local`
  with outcome `error` and class `overloaded`, then `google` with outcome
  `answered`. In `summary.json`, `targets.mixed` must have one total item and
  one answered item, with fallback count `1`, rate `1`, and `by_model` equal to
  `{"google": 1}`.
  [Mixed list assertions at `71e6285`, lines 82–134](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/71e628567e27df7699f09e15c8ccb9cc02b736e3/cmd/evaluator/fallback_e2e_test.go#L82-L134).

`readFallbackArtifact` finds exactly one match for the requested artifact under
`results/<run-name>/*/`, then passes the containing run directory and filename
to the existing `readRunArtifact` helper.
[Artifact lookup at `71e6285`, lines 300–328](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/71e628567e27df7699f09e15c8ccb9cc02b736e3/cmd/evaluator/fallback_e2e_test.go#L300-L328),
[Shared artifact reader at `71e6285`, line 391](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/71e628567e27df7699f09e15c8ccb9cc02b736e3/cmd/evaluator/contract_test.go#L391).

## Credential redaction in `run`

`TestRunRedactsAuthFailure` checks that Google receives the dummy credential in
`x-goog-api-key`. The handler echoes the received header value in the JSON error
body of its HTTP 401 response. The test expects one Google request, exit `1`,
and a failed answer row with terminal class `auth`.
[401 case and handler at `71e6285`, lines 136–178](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/71e628567e27df7699f09e15c8ccb9cc02b736e3/cmd/evaluator/fallback_e2e_test.go#L136-L178).

`runFallbackFixture` sets the entire child environment from the case's
credential map. After the child returns, it scans stdout and stderr separately
for every dummy value, then walks the fixture directory to scan relative paths
and file contents. The scan runs before exit status checks, so it also covers
partial and unexpected files on failure. Leak diagnostics identify the stream,
file, or path scan and the environment variable name without printing the
credential value.
[Child environment and leak scan at `71e6285`, lines 215–283](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/71e628567e27df7699f09e15c8ccb9cc02b736e3/cmd/evaluator/fallback_e2e_test.go#L215-L283).

## Isolating output destination failures in `run`

`TestEvaluatorRunOutputDirIsFile` sets `run.output_dir` to an existing regular
file in the case's temporary directory. A valid one-item JSONL dataset, the
shared TypeSafe `httptest` fixture returning a valid answer, and a dummy
credential isolate the destination as the failing input. The case invokes the
compiled binary with `run -decisions catalog.toml -eval evaluacion.toml`
and requires `errors.As` to find an `*exec.ExitError` whose `ExitCode()` is `5`.
The CLI runs the evaluation before calling `report.Write`. The regular file
blocks creation of the run-name and timestamp directories, so the write error
maps to `exitcode.Environment`.
[Output destination test at `00e2a80`, lines 13–40](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/00e2a803358511178939dba01e8c343fe17865f9/cmd/evaluator/run_output_dir_test.go#L13-L40),
[Run execution and write error handling at `00e2a80`, lines 62–71](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/00e2a803358511178939dba01e8c343fe17865f9/cmd/evaluator/run.go#L62-L71).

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

At `71e6285`, the review ran `TestRunLocalOnlyExhausted`,
`TestRunHTTP529Fallback`, and `TestRunRedactsAuthFailure` individually. Each CLI
invocation reached the stub, exited `8` with `not implemented` on stderr, and
failed its exit-code assertion against `1`, `0`, or `1`, respectively. The review
checked the intended HTTP traffic, report contents, and credential redaction
assertions by source inspection. The recorded executions established the
skeleton failure. The local review record is
`plan/aaaaa-evaluador-pregunta-a-modelos-de-de/15.md:51–52`.

For selection and probe behavior, see the [existing `evaluator check` reference](evaluator-check-selection.md).
