---
name: metrics-example-verification
description: Consult this entry to independently verify the JSON example for run metrics and test its comparator.
metadata:
  tipo: metodologia
---

# Independently verifying the run metrics example

Use the verifier when changing the complete JSON example or reviewing whether
its published metrics follow the artifact contract. Run it from the repository
root.

```sh
go run ./scripts/verify-metrics-example.go vault/spec/metrics.md
```

The verifier recomputes the summary from the example's answer rows, schema
version, and effective `summary.run` parameters. It checks the stored `correct`
and `fallback` indicators against independently derived values and compares the
published summary by path using the contract's absolute tolerance of `1e-9`
for fractional values. It also sets the expected `summary.targets.a.accuracy`
to `0` in memory and checks that the comparator reports exactly one discrepancy
at that path. The command exits with a nonzero status if either check fails.
[Run metrics and outputs](../spec/metrics.md),
[internal recomputation](../spec/metrics.md#internal-recomputation).

## Verification evidence

- `vault/spec/metrics.md` at `8e749d5` introduced the versioned contract and
  complete example. At `80315f7`, the example corrected the six `choice`
  Brier values across the target totals and the `hard` and `wrong_expected`
  tags. With `x` as the expected option, the example yields `1.62` for
  target `a` and `1.28` for target `b`.
  [Initial specification](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/8e749d5f09b03088f25d075e80da65218b2b8d50/vault/spec/metrics.md),
  [corrected example](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/80315f76bb4351a98536737da272819e3b77e66b/vault/spec/metrics.md#complete-example).
- The approved independent recomputation matched all 278 summary paths
  across six rows at `1e-9`. It covered the zero score index, the explicit
  zero output tariff, `null` accuracy at zero coverage, and `null` score
  error for `b`. The in-memory mutation produced one isolated discrepancy at
  `summary.targets.a.accuracy`. The acceptance record is in
  `plan/aaaaa-evaluador-pregunta-a-modelos-de-de/07.md`, lines 56–63.
