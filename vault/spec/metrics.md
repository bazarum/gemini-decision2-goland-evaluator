# Run metrics and outputs

`evaluator run` writes `answers.jsonl`, `summary.json`, and `report.md`
under `<run.output_dir>/<run.name>/<YYYYMMDD-HHMMSS>/`. The default output
directory is `results`. The integer `schema_version` in `summary.json` is
`1` for the bundle described here and governs all three files.

The JSON artifacts emit every declared field, including fields whose value
is `null`. Use `[]` for an empty list and `{}` for an empty keyed object.
Zero is a known value. Artifacts omit the item context, request state,
credentials, and free-text errors.

## `answers.jsonl`

Each line is one JSON object for a unique `(item_id, target)` pair. Include
one row for each item and each run target, including failed pairs. The item
fields `item_id`, `question_id`, `kind`, `tags`, `expected`, and
`expected_score_index` agree across targets for the same item.

| Field | JSON type | Meaning |
|---|---|---|
| `item_id`, `target`, `question_id` | string | Dataset item ID, configured target name, and normalized question ID |
| `kind` | string | `noul`, `choice`, or `score` |
| `tags` | array of strings | Item tags |
| `expected` | string | `yes` or `no` for `noul`, an option ID for `choice`, or a level name for `score` |
| `expected_score_index` | nonnegative integer or `null` | Zero-based index from `dataset.LevelIndex` for `score`. Emit `null` for the other kinds. |
| `noul`, `score` | number or `null` | P(yes) or the fractional level value, according to kind |
| `choice` | string or `null` | Normalized winning option ID |
| `probabilities` | object of numbers or `null` | Full normalized distribution with the keys defined below |
| `confidence` | number in [0, 1] or `null` | Evaluator-normalized confidence |
| `provider_confidence` | number or `null` | Confidence reported by the provider, when available |
| `model` | string or `null` | Catalog key of the model that answered |
| `correct`, `fallback` | boolean or `null` | Derived indicators defined below |
| `latency_ms` | nonnegative integer or `null` | Elapsed milliseconds to resolve the pair, including retries, waits, and fallback. Use `null` when unmeasured. |
| `terminal_error_class` | string or `null` | Normalized class of the final pair failure. Use `null` for an answer. |
| `attempts` | array of objects | Attempt trace in execution order |

On an answered row, populate the value field for its kind and set the
other two value fields to `null`. Each answered row has a distribution,
normalized confidence, model, and both derived indicators.

| Kind | Value field | Distribution keys | Normalized confidence |
|---|---|---|---|
| `noul` | `noul` | `yes` and `no`, with P(yes) and 1 − P(yes) | `max(p_yes, 1 − p_yes)` |
| `choice` | `choice` | All declared option IDs | Probability of the winning option. Use the first option in declaration order on a tie. |
| `score` | `score` | All zero-based level indices as decimal strings, from `"0"` through the last index | `max(0, 1 − MAD / MAD_uniform)` |

Distribution values are probabilities in [0, 1] and sum to 1. For
`score`, the value is the probability-weighted mean of the indices.
`MAD` is the probability-weighted mean absolute deviation from that mean.
`MAD_uniform` is the same calculation for a uniform distribution over
the same indices. The provider confidence is informational.

On a failed row, set `noul`, `choice`, `score`, `probabilities`,
`confidence`, `provider_confidence`, `model`, `correct`, and `fallback`
to `null`. Preserve the item fields, pair latency when measured, and all
recorded attempts. The normalized error classes are `invalid`, `auth`,
`safety`, `context`, `model_missing`, `rate_limit`, `overloaded`, and
`network`. [Decision model contract](decision-models.md)

Each attempt has these fields.

| Field | JSON type | Meaning |
|---|---|---|
| `model`, `provider` | string | Model and provider keys from the catalog |
| `provider_model` | string or `null` | Actual model version or identifier reported by the provider, when available |
| `outcome` | string | `answered` or `error` |
| `error_class` | string or `null` | Normalized class for an error, `null` for an answer |
| `latency_ms` | nonnegative integer or `null` | Measured duration of this attempt in milliseconds, or `null` when unmeasured |
| `input_tokens`, `output_tokens` | nonnegative integer or `null` | Reported token counts, with each unavailable count set to `null` |

The trace can be empty when the pair fails before any attempt. An answered
row has one `answered` attempt at the end of its trace with the same
`model` as the row. A failed row has zero `answered` attempts. Record the
terminal class from the failure that ended resolution of the pair. An
exhausted chain uses the last attempt's class. A cancellation or timeout
that ends resolution uses `network`.

## `summary.json`

The root object contains `schema_version`, `run`, `targets`, and
`suspicious`. Store the effective scoring, routing, and pricing parameters
used by the run so they can be read with the results.

| Field in `run` | JSON type | Meaning |
|---|---|---|
| `name` | string | Effective run name |
| `id` | string | Run identifier used as the final directory component |
| `thresholds` | array of numbers in [0, 1] | Effective thresholds in configuration order |
| `score_tolerance` | nonnegative number | Effective tolerance in level units |
| `model_chains` | object of nonempty string arrays | Resolved catalog model keys per target, in attempt preference order |
| `prices` | object keyed by catalog model key | One object per model in the resolved chains, with nonnegative numbers `input_eur_per_million` and `output_eur_per_million` in EUR per million tokens. Include zero rates. |

`targets` has one object per target in `run.model_chains`. Each target
object contains the metrics below and a `by_tag` object with the same
metrics for each tag observed among that target's rows. Each tag selects
all rows carrying it, including failures. A row bearing multiple tags
contributes once to each of them.

For an answered row, derive `correct` by comparing the normalized result
with the expected result. For `noul`, the result is `yes` when
`p_yes >= 0.5` and `no` otherwise. For `choice`, use the normalized option
ID. For `score`, use
`abs(score − expected_score_index) <= run.score_tolerance`.

Derive `fallback` on each answered row by comparing the winning model with
the first key in its target's stored chain. It is true when the keys differ.

| Field | JSON type | Calculation within the target or tag |
|---|---|---|
| `total_items` | nonnegative integer | Count all rows |
| `answered` | nonnegative integer | Count rows with an answer |
| `accuracy` | rate | Correct answers divided by `answered` |
| `thresholds` | array of objects | One object per entry in `run.thresholds`, in the same order. Each has the numeric `threshold` and two rates, `coverage` and `accuracy`. Coverage is the count of answers with normalized confidence at least the threshold divided by `answered`. Accuracy is the correct answers in that qualifying set divided by the size of the set. |
| `brier` | object with `noul` and `choice` numbers or `null` | For answered `noul`, mean of `(p_yes − y)²`, where `y` is 1 for expected `yes` and 0 for expected `no`. For answered `choice`, mean of the sum over all options of `(p_option − y_option)²`, where `y_option` is 1 for the expected option and 0 for the others. |
| `score_error` | nonnegative number or `null` | Mean of `abs(score − expected_score_index)` over answered `score` rows, in level units |
| `latency_ms` | object with `p50` and `p95`, each a nonnegative integer or `null` | Sort the observed pair latencies in ascending order, including those of failed pairs. For percentile `p` and `n` observations, take the value at one-based position `ceil(p × n / 100)`. |
| `tokens` | object with `input` and `output`, each a nonnegative integer or `null` | Sum each channel separately across `answered` attempts. An unknown token count makes the sum for its channel `null`. |
| `cost_eur` | nonnegative number or `null` | For each `answered` attempt and channel, multiply its token count by the corresponding price for that attempt's model and divide by 1,000,000. Sum the contributions. A zero rate contributes zero even when usage is unknown. An unknown count at a positive rate makes the total `null`. |
| `fallback` | object with nonnegative integer `count`, rate `rate`, and count object `by_model` | Count answered rows whose derived `fallback` is true. Divide that count by `answered` for the rate and group those rows by winning model for `by_model`. |
| `errors` | object of nonnegative integer counts | Count each failed row once under its `terminal_error_class`, regardless of the number of attempts. |

A rate is a number in [0, 1] or `null`. Use `null` for a zero
denominator or an unobserved metric such as an empty mean or percentile.
Counts and empty sums are zero. Keyed count objects contain only keys with
positive counts.

### Trap cases

`suspicious` contains `flagged` and `total` as nonnegative integers,
`detection_rate` as a rate, and `by_tag` as an object of tag-specific
records with the same three metrics. The population consists of unique
`item_id` values tagged `wrong_expected`. Count each item once globally and
once per tag it carries, including `wrong_expected`. Emit tag records for
tags observed in this population. The rate is `flagged / total`.

Flag an item if every target in `run.model_chains` answered, every answer
is incorrect under the rules above, every normalized confidence is at
least 0.8, and the targets agree on one discrete answer. Compare the
`yes` or `no` result for `noul`, the option ID for `choice`, and the
nearest integer level for `score`. Break a score rounding tie toward the
lower level. An unanswered target prevents a flag.

For `false_premise`, use the item's ordinary expected value, which
identifies the response that rejects the premise. Its accuracy for each
target is the `by_tag.false_premise.accuracy` metric when that tag occurs.

## `report.md`

Render the following Markdown tables from `summary.json`.

| Table | Columns |
|---|---|
| Target summary | Target, total items, answered, accuracy |
| Confidence thresholds | Target, threshold, coverage, accuracy |
| Calibration and score | Target, noul Brier, choice Brier, score error in level units |
| Latency and usage | Target, p50 and p95 in ms, input tokens, output tokens, cost in EUR |
| Fallback | Target, fallback count, rate, counts by winning model |
| Errors | Target, counts by terminal error class |
| Trap cases | Scope (overall or tag), suspicious flagged, total, detection rate. Include each target's `false_premise` accuracy when present. |
| Tags | Target, tag, and the same metrics as the target tables for each tag subset |

Format rates as percentages with two decimal places, costs in EUR with six
decimal places, and latencies as integer milliseconds. Render all
`null` values as `—`. These display formats apply only to the Markdown.

## Internal recomputation

1. Read `answers.jsonl` and use only `schema_version` and the effective
   `run` metadata from `summary.json` as inputs. Use the stored target
   chains as the target set. Group the rows by target, by tag within each
   target, and by item ID across targets.
2. Use the normalized response fields and the terminal class to distinguish
   answered and failed rows. Derive correctness and fallback from the
   answer, expected fields, tolerance, and model chain before comparing
   those booleans with the stored `correct` and `fallback`. Failed rows
   have `null` for both indicators.
3. Recompute the target, tag, and suspicious metrics using the formulas
   above. Compare the result with the stored aggregates by field and group,
   including the ordered threshold lists. Compare integer fields,
   booleans, keys, and `null` exactly. For numeric fields that permit
   fractional values, the maximum absolute difference is `1e-9`.
4. Derive `report.md` from the summary. The two JSON artifacts contain
   all inputs required for this procedure without TOML, the dataset, or
   provider calls.

Recomputation is part of the internal contract of `run` and its acceptance
review, with no subcommand, arguments, messages, or exit codes of its own.

`evaluator check [target]` is reserved for the per-model liveness probe. It
prints latency, provider-reported model version, and token counts on stdout
when available and makes no writes to `results/`. Its exit codes are `0`
when every model answers, `1` when a model fails to answer after the allowed
attempts, `2` for incorrect usage, `4` for invalid configuration or an
unknown target, and `5` for an incomplete environment.

## Complete example

Each object in `answers` represents one line of `answers.jsonl`.
`summary` is the full expected `summary.json`. The example uses synthetic
provider keys and leaves provider-reported versions and confidence absent.

```json
{
  "answers": [
    {
      "item_id": "binary",
      "target": "a",
      "question_id": "q",
      "kind": "noul",
      "tags": ["easy"],
      "expected": "yes",
      "expected_score_index": null,
      "noul": 0.9,
      "choice": null,
      "score": null,
      "probabilities": {"yes": 0.9, "no": 0.1},
      "confidence": 0.9,
      "provider_confidence": null,
      "model": "m1",
      "correct": true,
      "fallback": false,
      "latency_ms": 10,
      "terminal_error_class": null,
      "attempts": [
        {
          "model": "m1",
          "provider": "p1",
          "provider_model": null,
          "outcome": "answered",
          "error_class": null,
          "latency_ms": 10,
          "input_tokens": 10,
          "output_tokens": 2
        }
      ]
    },
    {
      "item_id": "multiple",
      "target": "a",
      "question_id": "q",
      "kind": "choice",
      "tags": ["hard", "wrong_expected"],
      "expected": "x",
      "expected_score_index": null,
      "noul": null,
      "choice": "y",
      "score": null,
      "probabilities": {"x": 0.1, "y": 0.9},
      "confidence": 0.9,
      "provider_confidence": null,
      "model": "m2",
      "correct": false,
      "fallback": true,
      "latency_ms": 25,
      "terminal_error_class": null,
      "attempts": [
        {
          "model": "m1",
          "provider": "p1",
          "provider_model": null,
          "outcome": "error",
          "error_class": "model_missing",
          "latency_ms": 5,
          "input_tokens": null,
          "output_tokens": null
        },
        {
          "model": "m2",
          "provider": "p1",
          "provider_model": null,
          "outcome": "answered",
          "error_class": null,
          "latency_ms": 20,
          "input_tokens": 20,
          "output_tokens": 4
        }
      ]
    },
    {
      "item_id": "ordered",
      "target": "a",
      "question_id": "q",
      "kind": "score",
      "tags": ["hard"],
      "expected": "low",
      "expected_score_index": 0,
      "noul": null,
      "choice": null,
      "score": 0.25,
      "probabilities": {"0": 0.75, "1": 0.25},
      "confidence": 0.25,
      "provider_confidence": null,
      "model": "m1",
      "correct": true,
      "fallback": false,
      "latency_ms": 30,
      "terminal_error_class": null,
      "attempts": [
        {
          "model": "m1",
          "provider": "p1",
          "provider_model": null,
          "outcome": "answered",
          "error_class": null,
          "latency_ms": 30,
          "input_tokens": 0,
          "output_tokens": 0
        }
      ]
    },
    {
      "item_id": "binary",
      "target": "b",
      "question_id": "q",
      "kind": "noul",
      "tags": ["easy"],
      "expected": "yes",
      "expected_score_index": null,
      "noul": 0.8,
      "choice": null,
      "score": null,
      "probabilities": {"yes": 0.8, "no": 0.2},
      "confidence": 0.8,
      "provider_confidence": null,
      "model": "m3",
      "correct": true,
      "fallback": false,
      "latency_ms": 11,
      "terminal_error_class": null,
      "attempts": [
        {
          "model": "m3",
          "provider": "p2",
          "provider_model": null,
          "outcome": "answered",
          "error_class": null,
          "latency_ms": 11,
          "input_tokens": 30,
          "output_tokens": 0
        }
      ]
    },
    {
      "item_id": "multiple",
      "target": "b",
      "question_id": "q",
      "kind": "choice",
      "tags": ["hard", "wrong_expected"],
      "expected": "x",
      "expected_score_index": null,
      "noul": null,
      "choice": "y",
      "score": null,
      "probabilities": {"x": 0.2, "y": 0.8},
      "confidence": 0.8,
      "provider_confidence": null,
      "model": "m3",
      "correct": false,
      "fallback": false,
      "latency_ms": 21,
      "terminal_error_class": null,
      "attempts": [
        {
          "model": "m3",
          "provider": "p2",
          "provider_model": null,
          "outcome": "answered",
          "error_class": null,
          "latency_ms": 21,
          "input_tokens": 40,
          "output_tokens": 8
        }
      ]
    },
    {
      "item_id": "ordered",
      "target": "b",
      "question_id": "q",
      "kind": "score",
      "tags": ["hard"],
      "expected": "low",
      "expected_score_index": 0,
      "noul": null,
      "choice": null,
      "score": null,
      "probabilities": null,
      "confidence": null,
      "provider_confidence": null,
      "model": null,
      "correct": null,
      "fallback": null,
      "latency_ms": 31,
      "terminal_error_class": "network",
      "attempts": [
        {
          "model": "m3",
          "provider": "p2",
          "provider_model": null,
          "outcome": "error",
          "error_class": "network",
          "latency_ms": 31,
          "input_tokens": null,
          "output_tokens": null
        }
      ]
    }
  ],
  "summary": {
    "schema_version": 1,
    "run": {
      "name": "metrics-example",
      "id": "20261220-120000",
      "thresholds": [0.8, 1],
      "score_tolerance": 0.25,
      "model_chains": {"a": ["m1", "m2"], "b": ["m3"]},
      "prices": {
        "m1": {"input_eur_per_million": 1, "output_eur_per_million": 2},
        "m2": {"input_eur_per_million": 3, "output_eur_per_million": 4},
        "m3": {"input_eur_per_million": 2, "output_eur_per_million": 0}
      }
    },
    "targets": {
      "a": {
        "total_items": 3,
        "answered": 3,
        "accuracy": 0.6666666666666666,
        "thresholds": [
          {"threshold": 0.8, "coverage": 0.6666666666666666, "accuracy": 0.5},
          {"threshold": 1, "coverage": 0, "accuracy": null}
        ],
        "brier": {"noul": 0.01, "choice": 0.02},
        "score_error": 0.25,
        "latency_ms": {"p50": 25, "p95": 30},
        "tokens": {"input": 30, "output": 6},
        "cost_eur": 9e-05,
        "fallback": {"count": 1, "rate": 0.3333333333333333, "by_model": {"m2": 1}},
        "errors": {},
        "by_tag": {
          "easy": {
            "total_items": 1,
            "answered": 1,
            "accuracy": 1,
            "thresholds": [
              {"threshold": 0.8, "coverage": 1, "accuracy": 1},
              {"threshold": 1, "coverage": 0, "accuracy": null}
            ],
            "brier": {"noul": 0.01, "choice": null},
            "score_error": null,
            "latency_ms": {"p50": 10, "p95": 10},
            "tokens": {"input": 10, "output": 2},
            "cost_eur": 1.4e-05,
            "fallback": {"count": 0, "rate": 0, "by_model": {}},
            "errors": {}
          },
          "hard": {
            "total_items": 2,
            "answered": 2,
            "accuracy": 0.5,
            "thresholds": [
              {"threshold": 0.8, "coverage": 0.5, "accuracy": 0},
              {"threshold": 1, "coverage": 0, "accuracy": null}
            ],
            "brier": {"noul": null, "choice": 0.02},
            "score_error": 0.25,
            "latency_ms": {"p50": 25, "p95": 30},
            "tokens": {"input": 20, "output": 4},
            "cost_eur": 7.6e-05,
            "fallback": {"count": 1, "rate": 0.5, "by_model": {"m2": 1}},
            "errors": {}
          },
          "wrong_expected": {
            "total_items": 1,
            "answered": 1,
            "accuracy": 0,
            "thresholds": [
              {"threshold": 0.8, "coverage": 1, "accuracy": 0},
              {"threshold": 1, "coverage": 0, "accuracy": null}
            ],
            "brier": {"noul": null, "choice": 0.02},
            "score_error": null,
            "latency_ms": {"p50": 25, "p95": 25},
            "tokens": {"input": 20, "output": 4},
            "cost_eur": 7.6e-05,
            "fallback": {"count": 1, "rate": 1, "by_model": {"m2": 1}},
            "errors": {}
          }
        }
      },
      "b": {
        "total_items": 3,
        "answered": 2,
        "accuracy": 0.5,
        "thresholds": [
          {"threshold": 0.8, "coverage": 1, "accuracy": 0.5},
          {"threshold": 1, "coverage": 0, "accuracy": null}
        ],
        "brier": {"noul": 0.04, "choice": 0.08},
        "score_error": null,
        "latency_ms": {"p50": 21, "p95": 31},
        "tokens": {"input": 70, "output": 8},
        "cost_eur": 0.00014,
        "fallback": {"count": 0, "rate": 0, "by_model": {}},
        "errors": {"network": 1},
        "by_tag": {
          "easy": {
            "total_items": 1,
            "answered": 1,
            "accuracy": 1,
            "thresholds": [
              {"threshold": 0.8, "coverage": 1, "accuracy": 1},
              {"threshold": 1, "coverage": 0, "accuracy": null}
            ],
            "brier": {"noul": 0.04, "choice": null},
            "score_error": null,
            "latency_ms": {"p50": 11, "p95": 11},
            "tokens": {"input": 30, "output": 0},
            "cost_eur": 6e-05,
            "fallback": {"count": 0, "rate": 0, "by_model": {}},
            "errors": {}
          },
          "hard": {
            "total_items": 2,
            "answered": 1,
            "accuracy": 0,
            "thresholds": [
              {"threshold": 0.8, "coverage": 1, "accuracy": 0},
              {"threshold": 1, "coverage": 0, "accuracy": null}
            ],
            "brier": {"noul": null, "choice": 0.08},
            "score_error": null,
            "latency_ms": {"p50": 21, "p95": 31},
            "tokens": {"input": 40, "output": 8},
            "cost_eur": 8e-05,
            "fallback": {"count": 0, "rate": 0, "by_model": {}},
            "errors": {"network": 1}
          },
          "wrong_expected": {
            "total_items": 1,
            "answered": 1,
            "accuracy": 0,
            "thresholds": [
              {"threshold": 0.8, "coverage": 1, "accuracy": 0},
              {"threshold": 1, "coverage": 0, "accuracy": null}
            ],
            "brier": {"noul": null, "choice": 0.08},
            "score_error": null,
            "latency_ms": {"p50": 21, "p95": 21},
            "tokens": {"input": 40, "output": 8},
            "cost_eur": 8e-05,
            "fallback": {"count": 0, "rate": 0, "by_model": {}},
            "errors": {}
          }
        }
      }
    },
    "suspicious": {
      "flagged": 1,
      "total": 1,
      "detection_rate": 1,
      "by_tag": {
        "hard": {"flagged": 1, "total": 1, "detection_rate": 1},
        "wrong_expected": {"flagged": 1, "total": 1, "detection_rate": 1}
      }
    }
  }
}
```
