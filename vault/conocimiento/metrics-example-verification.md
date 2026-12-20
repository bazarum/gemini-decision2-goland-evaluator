---
name: metrics-example-verification
description: Consult this entry to independently verify the JSON example for run metrics and test its comparator.
metadata:
  tipo: metodologia
---

# Independently verifying the run metrics example

Use the artifact contract and metric definitions in the specification.
[Run metrics and outputs](../spec/metrics.md),
[internal recomputation](../spec/metrics.md#internal-recomputation).

1. Extract the complete JSON example and decode it with `encoding/json` in a
   temporary Go program run with `go run`. Take the six `answers` rows, the
   schema version, and the effective parameters in `summary.run` as the
   inputs. Hold the published aggregates aside as the expected result.
2. Group the rows by target, by tag within each target, and by item ID across
   targets. Identify answered and failed rows from the normalized response
   fields and terminal error class. For each answered row, derive correctness
   from the response and the expected value, using the stored score tolerance
   for `score`, and derive fallback by comparing the winning model with the
   first model in the stored target chain. Failed rows yield `null` for both
   indicators. Check the derived values against the stored `correct` and
   `fallback` fields and use the derived values to build the aggregates.
3. Compare the rebuilt summary recursively by path, checking object keys and
   array order, including the ordered thresholds. Compare integer fields,
   booleans, and `null` exactly. Allow an absolute difference of at most `1e-9`
   for fields that permit fractional values.
4. After the baseline comparison passes, change only
   `summary.targets.a.accuracy` in the expected summary in memory to `0` and
   compare again with the same recomputed result. The comparison must report
   exactly one mismatch at that path, with computed `0.6666666666666666` and
   mutated expected `0`. This checks that the comparator detects and locates
   the changed value while the rows and effective parameters stay fixed.

For the `choice` Brier calculation, use `x`, the expected option, as the
one-hot outcome. Both targets selected `y`. Target `a` assigns `{x:0.1,y:0.9}`
and yields `1.62`. Target `b` assigns `{x:0.2,y:0.8}` and yields `1.28`.
Each target has one `choice` observation, tagged `hard` and `wrong_expected`,
so its value appears in the target total and both tag aggregates.

## Verification evidence

- `vault/spec/metrics.md` at `8e749d5` introduced the versioned contract and
  complete example. At `80315f7`, the example corrected the six `choice`
  Brier values across the target totals and the two tags.
  [Initial specification](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/8e749d5f09b03088f25d075e80da65218b2b8d50/vault/spec/metrics.md),
  [corrected example](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/80315f76bb4351a98536737da272819e3b77e66b/vault/spec/metrics.md#complete-example).
- The approved independent recomputation matched all 278 summary paths
  across six rows at `1e-9`. It covered the zero score index, the explicit
  zero output tariff, `null` accuracy at zero coverage, and `null` score
  error for `b`. The in-memory mutation produced one isolated discrepancy at
  `summary.targets.a.accuracy`. The acceptance record is in
  `plan/aaaaa-evaluador-pregunta-a-modelos-de-de/07.md`, lines 56–63.
