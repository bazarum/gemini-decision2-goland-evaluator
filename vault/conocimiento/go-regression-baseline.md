---
name: go-regression-baseline
description: Consult this entry to compare Go test failures when a panic stops a package before later tests run.
metadata:
  tipo: metodologia
---

# Diagnosing a red Go suite against an isolated baseline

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
The task closure requirement in `CLAUDE.md` calls for a green
`go test ./...`, along with green build and static analysis checks.
[Canonical commands](../../CLAUDE.md#canonical-commands).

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
