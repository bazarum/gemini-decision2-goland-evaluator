---
name: go-regression-baseline
description: Consult this entry to verify full Go regression at task closure or compare Go test failures against a baseline.
metadata:
  tipo: metodologia
---

# Go regression verification and baseline diagnosis

## Full regression at task closure

Run the full verifier from the Go module root when checking a task for closure,
including after integration of work covered by an authorized partial regression.

```sh
go run ./scripts/verify-go-regression.go
```

The verifier runs `go test ./...`, `go vet ./...`, and `go build ./...` in that
order, across all packages and without filters or interactive prompts. It
forwards each command's standard output and standard error and prints its exit
code on a separate line. It runs all three checks even if one fails and exits
with `0` only when all three succeed.
[Canonical task closure checks](../../CLAUDE.md#canonical-commands).

## Diagnosing a red Go suite against an isolated baseline

1. Run `go test ./...` from the module root on the revision under review.
   Preserve the command, commit ID, process exit code, and full output.
   Repeat in a detached Git worktree at the chosen baseline with the same
   Go version and test environment. Save both suite results even if later
   diagnostic runs pass.
2. Collect the package and exact top-level test name for every failure
   observed in either run. An unrecovered panic can end the package test
   process, leaving later tests with an unknown result. Rerun each affected
   package without its already recorded panicking tests to find any further
   failures, adding them to the comparison.
3. From the repository root, run the verifier once for each identified
   package and exact top-level test name.

   ```sh
   go run ./scripts/verify-go-test-baseline.go \
     -base "$baseline_ref" -revision "$review_ref" -package "$package_path" -test "$test_name"
   ```

   The verifier runs the exact test without caching in two temporary detached
   worktrees with the same environment. It checks the JSON events for a start
   event for the selected test in each revision. Save the printed commands,
   commit IDs, full output, and both `go test` exit codes. Record the verifier's
   exit code separately. A zero exit code means both results were collected,
   including any test failures. A nonzero exit code signals incomplete
   verification. Use the output to capture the failed assertion or the panic
   message and originating frame for each failure.
4. Classify a failure as pre-existing when the same test reproduces the same
   failure on the baseline. A baseline pass or a different failure needs its
   own investigation. A test that was never reached in a full run has no
   result until it is exercised separately.

Record the regression diagnosis alongside the full-suite result.

## TypeSafe regression review

| Revision | Full-suite exit code | Failure that stopped `internal/decision` |
| --- | ---: | --- |
| `dcc4861` (pre-adapter baseline) | 1 | `TestFactoryChainRedactsAuthError` reached `typeSafe.Decide`, which panicked with `no implementado`. The package stopped before `TestGoogleContract` ran. |
| `fa0d0b3` (evaluated revision) | 1 | `TestGoogleContract` reached `google.Decide`, which panicked with `no implementado`. |

To repeat the comparison from a checkout that contains the verifier, run this
from the repository root.

```sh
go run ./scripts/verify-go-test-baseline.go \
  -base dcc4861 -revision fa0d0b3 -package ./internal/decision -test TestGoogleContract
```

In the original review, both isolated runs reached `TestGoogleContract/respuesta`
and reproduced the panic at `internal/decision/google.go:19`. Go exited `1`
and `ralph-loop prevalidar-test` exited `8` on each revision. This identified
the Google failure as pre-existing. In separate named runs, the factory test
exited `1` with the TypeSafe panic at `dcc4861` and passed with exit `0` at
`fa0d0b3`.

The original review isolated all 14 test functions that failed at `fa0d0b3`.
Each exited `1` in three runs on the evaluated revision and one on the
baseline. No new failures were observed in that comparison. The original
suite results and the per-test inventory were recorded in
`plan/aaaaa-evaluador-pregunta-a-modelos-de-de/18.md`, lines 61–78.

- Baseline source at `dcc4861`.
  [Factory test](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/dcc4861b6a11d45a5c3d3f2197483245f652385b/internal/decision/factory_test.go#L68-L131),
  [TypeSafe panic](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/dcc4861b6a11d45a5c3d3f2197483245f652385b/internal/decision/typesafe.go#L18-L20),
  [Google test](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/dcc4861b6a11d45a5c3d3f2197483245f652385b/internal/decision/google_test.go#L97-L105),
  [Google panic](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/dcc4861b6a11d45a5c3d3f2197483245f652385b/internal/decision/google.go#L18-L20).
- Evaluated source at `fa0d0b3`.
  [Factory test](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/fa0d0b377b29884f13c6e4cd8340272866268e73/internal/decision/factory_test.go#L68-L131),
  [TypeSafe implementation](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/fa0d0b377b29884f13c6e4cd8340272866268e73/internal/decision/typesafe.go#L38),
  [Google test](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/fa0d0b377b29884f13c6e4cd8340272866268e73/internal/decision/google_test.go#L97-L105),
  [Google panic](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/fa0d0b377b29884f13c6e4cd8340272866268e73/internal/decision/google.go#L18-L20).

## Staged regression before `run` integration at `e55ba8a`

When the plan explicitly authorizes a partial regression, record the full
suite's failure and the partial result separately. For each run, preserve the
revision, command, Go version, exit code, and output. Cite the authorization,
name the excluded packages and tests, and tie each exclusion to the pending
implementation it exercises. Keep the unfiltered suite as the integration gate.

On December 21, 2026, the user corrected the plan to authorize a partial
regression for task 20, which delivered the provider factory and `check`.
The review recorded two results at `e55ba8a`.

- **Full suite.** `go test ./...` from the module root exited `1`.
  `TestEvaluatorRunSuccess` got CLI exit `8` instead of `0` and `not implemented`
  on stderr. The runner and report tests reached `panic: not implemented`.
- **Authorized partial regression.** The command below exited `0` on
  Go 1.26.5. An uncached repeat with `-count=1` also passed.

  ```sh
  go test $(go list ./... | grep -v -e /internal/runner -e /internal/report) \
    -skip '^(TestEvaluatorRun|TestRun)'
  ```

The partial run excluded these dependencies of task 21's `run` implementation.

- `internal/runner` exercises `runner.Execute`, which still panicked at
  [`internal/runner/runner.go:42`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/e55ba8aff32fd2f16e1830de0170fc482709f593/internal/runner/runner.go#L42).
- `internal/report` exercises `report.Write`, which still panicked at
  [`internal/report/report.go:21`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/e55ba8aff32fd2f16e1830de0170fc482709f593/internal/report/report.go#L21).
- Seven tests in `cmd/evaluator` exercised the `run` CLI contract while its
  normal execution path still returned through the stub. The filter skipped
  `TestEvaluatorRunSuccess`, `TestEvaluatorRunErrors`, `TestRunMissingKeyConfig`,
  `TestRunMissingKeyEnv`, `TestRunLocalOnlyExhausted`, `TestRunHTTP529Fallback`,
  and `TestRunRedactsAuthFailure`.
  [`cmd/evaluator/main.go:82–115`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/e55ba8aff32fd2f16e1830de0170fc482709f593/cmd/evaluator/main.go#L82-L115).

Task 20's authorization and results are recorded in
`plan/aaaaa-evaluador-pregunta-a-modelos-de-de/20.md:62–72`, including separate
passes for `go vet ./...` and `go build ./...`. The plan required a green,
unfiltered `go test ./...`, including `TestEvaluatorRunSuccess`, when task 21
integrated `run`. That requirement is recorded in
`plan/aaaaa-evaluador-pregunta-a-modelos-de-de/21.md:47–53` and follows the
project's [canonical task closure checks](../../CLAUDE.md#canonical-commands).

## Full regression after `run` integration at `00e2a80`

On December 21, 2026, task 21 closed the staged regression after `evaluator run`
was wired through `runner.Execute` and `report.Write` in `00e2a80`.
[CLI integration](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/00e2a803358511178939dba01e8c343fe17865f9/cmd/evaluator/run.go#L62-L71),
[runner](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/00e2a803358511178939dba01e8c343fe17865f9/internal/runner/runner.go#L43),
[report writer](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/00e2a803358511178939dba01e8c343fe17865f9/internal/report/report.go#L27).

The task 21 regression review recorded these exit codes in
`plan/aaaaa-evaluador-pregunta-a-modelos-de-de/21.md:58–63`.

| Command | Exit code | Result |
| --- | ---: | --- |
| `go test ./...` | 0 | All six packages with tests passed. The unfiltered suite included the packages and CLI tests omitted from task 20's partial run. |
| `go vet ./...` | 0 | No diagnostics. |
| `go build ./...` | 0 | No diagnostics. |
