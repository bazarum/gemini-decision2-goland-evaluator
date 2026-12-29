---
name: decision-apis
description: Consult this reference when adapting decision requests, classifying provider errors, or writing HTTP fixtures.
metadata:
  tipo: decision
commit: 3f45fcc
last_sync: 2026-12-20T17:11:20Z
---

## Pregunta investigada

What HTTP routes, headers, JSON fields and failure signals do Jev, Nimble on
Ollama and Gemini Decision 2 expose, and how do they fit the evaluator's
normalized request, answer and error types?

## Conclusión

Each endpoint accepts `Content-Type: application/json` and evaluates all
questions together. [Provider catalog](../../configs/decisions.toml).

| Catalog API and model | Method and configured URL | Authentication |
|---|---|---|
| `typesafe-systemone`, Jev | `POST https://api.typesafe.ai/v1/systemone` | `Authorization` with the `Bearer` scheme, from `TYPESAFE_API_KEY` |
| `typesafe-systemone`, Ollama Nimble | `POST http://localhost:11434/v1/systemone` | No authentication header for this local configuration |
| `google-decisions`, Gemini Decision 2 | `POST https://generativelanguage.googleapis.com/v1beta/decisions` | `x-goog-api-key` from `GEMINI_API_KEY` |

The routes relative to the configured base URLs are `/systemone` and
`/decisions`. [TypeSafe REST reference](https://docs.typesafe.ai/api/system-one),
[Ollama decision documentation](https://docs.ollama.com/capabilities/decision),
[Gemini Developer API guide](https://aistudio.google.com/docs/decisions-api).

### Request and response fields

Both APIs take `model` and a `questions` object. System One takes `state`
(string, object or array). Google takes `input` (string or typed content).
Encode structured evaluator state as JSON text for Google's string input.
The `answers` object echoes the question keys. Positional keys (`q0`, `q1`,
`q2`) keep internal IDs local. Ollama v0.35.0 includes keys in its prompt.
[TypeSafe OpenAPI schema](https://api.typesafe.ai/openapi.json),
[Ollama v0.35.0 request compiler](https://github.com/ollama/ollama/blob/v0.35.0/decision/systemone.go),
[Gemini Decisions input and question types](https://aistudio.google.com/docs/decisions-api#question-types).

Each question carries `type` and `instructions`. The evaluator uses 2–10
score levels.
[Evaluator model specification](../spec/decision-models.md),
[TypeSafe OpenAPI schema](https://api.typesafe.ai/openapi.json),
[Ollama v0.35.0 wire types](https://github.com/ollama/ollama/blob/v0.35.0/decision/types.go),
[Gemini Decisions REST examples](https://aistudio.google.com/docs/decisions-api).

| Kind | System One criteria | Google criteria | Answer fields |
|---|---|---|---|
| `noul` | Optional object with `true` and `false` descriptions | Optional object with `true_description` and `false_description` | `type`, `noul` for P(yes), and `confidence` on Google |
| `choice` | Object mapping option IDs to descriptions. Use `null` for an absent description | Object mapping option IDs to strings. Use an empty string for an absent description | `type`, `choice`, `probabilities` keyed by option ID, `confidence` |
| `score` | Array of ordered level descriptions | Array of ordered level descriptions | `type`, `score` as the expected zero-based level, `legend`, `probabilities`, `confidence`. Both maps use stringified level indices |

For Jev, response `model` is the answering model name, which may differ
from the requested alias. Ollama v0.35.0 echoes the requested tag in
`model`. It provides no separate revision or digest in this response.
Use the returned name or tag in `provider_model`. Both return
`usage.input_tokens` and `usage.output_tokens`. TypeSafe charges for input
tokens and reports output tokens even though they are free.
[TypeSafe OpenAPI schema](https://api.typesafe.ai/openapi.json),
[Ollama v0.35.0 handler](https://github.com/ollama/ollama/blob/v0.35.0/server/routes.go#L841-L930).

Gemini returns `usage.total_input_tokens` and `usage.total_output_tokens`
for the normalized counters. It also returns `usage.total_tokens` and
`usage.input_tokens_by_modality`, an array of `modality` / `tokens` pairs.
Decision 2 generates zero output tokens. Its documented response has
`answers` and `usage` with no `model` or `modelVersion` field. Leave
`provider_model` empty and use the catalog to identify the requested model.
[Gemini Decisions REST response](https://aistudio.google.com/docs/decisions-api#request).

Keep any provider `confidence` in `provider_confidence`. The evaluator
derives the binary distribution from P(yes) and computes its own confidence
as the likelier binary outcome, the highest choice probability or the
clamped score confidence from the level distribution. Preserve a reported
zero provider confidence as a value. [Normalized types](../../internal/decision/types.go),
[Confidence functions](../../internal/decision/confidence.go).

### JSON examples for fixtures

Each block is a synthetic request or HTTP 200 body for
`internal/decision/testdata/`. Each pair covers all three question kinds.

The local `TestTypeSafeContract` at `4a3994e` compares the request body byte
for byte against compact JSON with no trailing newline. It assigns question
keys by input position, so internal IDs `z`, `a`, and `m` become `q0`, `q1`,
and `q2`, respectively. The request body omits the internal IDs, and
normalization restores them as the answer keys. The request fixture uses the
alias `jev`, and the response fixture returns `jev-1.14.0` to verify that
`ProviderModel` records the responding version.
[Contract test](../../internal/decision/typesafe_test.go),
[request fixture](../../internal/decision/testdata/typesafe_request.json),
[response fixture](../../internal/decision/testdata/typesafe_response.json).

**Jev request**

```json
{
  "model": "jev-1.14.0",
  "state": "I was charged twice. Please fix it this week.",
  "questions": {
    "q0": {"type": "noul", "instructions": "Did the customer request a refund?", "criteria": {"true": "Requests money back.", "false": "Requests another correction."}},
    "q1": {"type": "choice", "instructions": "Which team owns this?", "criteria": {"billing": "Payment issues.", "support": "Software problems."}},
    "q2": {"type": "score", "instructions": "When is action requested?", "criteria": ["Any time", "This week", "Today"]}
  }
}
```

**Jev response**

```json
{
  "model": "jev-1.14.0",
  "answers": {
    "q0": {"type": "noul", "noul": 0.25},
    "q1": {"type": "choice", "choice": "billing", "probabilities": {"billing": 0.9, "support": 0.1}, "confidence": 0.82},
    "q2": {"type": "score", "score": 1.1, "probabilities": {"0": 0.1, "1": 0.7, "2": 0.2}, "legend": {"0": "Any time", "1": "This week", "2": "Today"}, "confidence": 0.6}
  },
  "usage": {"input_tokens": 132, "output_tokens": 12}
}
```

**Ollama request**

```json
{
  "model": "nimble:9b-q4_K_M",
  "state": "I was charged twice. Please fix it this week.",
  "questions": {
    "q0": {"type": "noul", "instructions": "Did the customer request a refund?", "criteria": {"true": "Requests money back.", "false": "Requests another correction."}},
    "q1": {"type": "choice", "instructions": "Which team owns this?", "criteria": {"billing": "Payment issues.", "support": "Software problems."}},
    "q2": {"type": "score", "instructions": "When is action requested?", "criteria": ["Any time", "This week", "Today"]}
  }
}
```

**Ollama response**

```json
{
  "model": "nimble:9b-q4_K_M",
  "answers": {
    "q0": {"type": "noul", "noul": 0.25},
    "q1": {"type": "choice", "choice": "billing", "probabilities": {"billing": 0.9, "support": 0.1}, "confidence": 0.5310044064},
    "q2": {"type": "score", "score": 1.1, "probabilities": {"0": 0.1, "1": 0.7, "2": 0.2}, "legend": {"0": "Any time", "1": "This week", "2": "Today"}, "confidence": 0.2701533008}
  },
  "usage": {"input_tokens": 380, "output_tokens": 3}
}
```

The local `TestGoogleContract` at `3f45fcc` compares the decoded request
JSON with the decoded fixture, allowing differences in object property
order and insignificant whitespace. The deliberately nonalphabetical IDs
`z`, `a`, and `m` map by input position to `q0`, `q1`, and `q2`,
respectively. The request check verifies those positional keys, and the
answer checks verify that normalization restores each original ID with its
corresponding answer. The success fixture uses 3 synthetic output tokens
to catch a dropped output counter. It omits the model version, so the test
expects an empty `ProviderModel`. With the HTTP 400 fixture, the test
expects a `*decision.Error` of class `safety` and zero normalized answers,
following the safety mapping below.
[Google contract test](../../internal/decision/google_test.go),
[request fixture](../../internal/decision/testdata/google_request.json),
[success fixture](../../internal/decision/testdata/google_response.json),
[safety fixture](../../internal/decision/testdata/google_safety.json).

**Google request**

```json
{
  "model": "gemini-decision-2",
  "input": "I was charged twice. Please fix it this week.",
  "questions": {
    "q0": {"type": "noul", "instructions": "Did the customer request a refund?", "criteria": {"true_description": "Requests money back.", "false_description": "Requests another correction."}},
    "q1": {"type": "choice", "instructions": "Which team owns this?", "criteria": {"billing": "Payment issues.", "support": "Software problems."}},
    "q2": {"type": "score", "instructions": "When is action requested?", "criteria": ["Any time", "This week", "Today"]}
  }
}
```

**Google response**

```json
{
  "answers": {
    "q0": {"type": "noul", "noul": 0.25, "confidence": 0.75},
    "q1": {"type": "choice", "choice": "billing", "probabilities": {"billing": 0.9, "support": 0.1}, "confidence": 0.9},
    "q2": {"type": "score", "score": 1.1, "probabilities": {"0": 0.1, "1": 0.7, "2": 0.2}, "legend": {"0": "Any time", "1": "This week", "2": "Today"}, "confidence": 0.59}
  },
  "usage": {
    "total_input_tokens": 128,
    "input_tokens_by_modality": [{"modality": "text", "tokens": 128}],
    "total_output_tokens": 0,
    "total_tokens": 128
  }
}
```

### Error bodies and evaluator mapping

TypeSafe's OpenAPI schema allows string or object `detail` on HTTP 400.
HTTP 422 uses a `detail` array with `loc`, `msg` and `type` entries.
The context-limit signal is `max_tokens_exceeded`, carried as
`detail.error_type` in the observed body below.
[TypeSafe OpenAPI schema](https://api.typesafe.ai/openapi.json),
[TypeSafe request errors](https://docs.typesafe.ai/api/errors),
[Published Jev API probe](https://jevaiguide.com/errors/max-tokens-exceeded/).

```json
{"detail":{"error_type":"max_tokens_exceeded"}}
```

```json
{"detail":[{"loc":["body","questions"],"msg":"Required field is absent.","type":"missing"}]}
```

Ollama's System One handler emits a top-level string `error`. This HTTP
404 body identifies a missing local model tag.
[Ollama v0.35.0 System One handler](https://github.com/ollama/ollama/blob/v0.35.0/server/routes.go#L841-L930).

```json
{"error":"model 'nimble:9b-q4_K_M' not found"}
```

Google Decisions returns an HTTP 400 body with string `error.code` and
`error.message` when input is blocked. The `safety` example below uses a
synthetic message for fixtures.
[Published `/decisions` safety response body](api-responses.md#errores-de-google).

```json
{"error":{"code":"safety","message":"The safety filter blocked the request."}}
```

The Decisions guide also documents HTTP 400 for request limits and validation
of question and option keys.
[Decisions request limits](https://aistudio.google.com/docs/decisions-api#limits).

Classify a recognized body code or an explicit provider message before
falling back to the HTTP status. When Google returns a generic code such as
`invalid_request` or `not_found`, let a message that explicitly identifies
the cause determine the class. A generic `not_found` requires a model-specific
signal to yield `model_missing`.
[Evaluator error classification at `53b2eb0`, lines 45–68](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/53b2eb021f334ec8468832ae6d1084c0546e95d4/vault/spec/decision-models.md#L45-L68).

The table maps those signals to [internal error classes](../../internal/decision/errors.go).
The provider examples distinguish published response bodies from reference
signals used for classification, including Google's Interactions codes
when they appear in a Decisions response.
[Jev error examples](api-responses.md#errores-de-jev),
[Ollama error examples](api-responses.md#errores-de-ollama-local),
[Google error examples and source distinctions](api-responses.md#errores-de-google).

| Internal class | `typesafe-systemone` | `google-decisions` |
|---|---|---|
| `invalid` | Other 400, 415, 422, or a 404 for the route itself | Other 400, including bad JSON, question or option key validation and per-question limits. Generic `invalid_request`, `parameter_unknown`, or a 404 for the route itself |
| `auth` | 401 or 403, missing required credential configuration, or Jev 402 for exhausted credits | 401 or 403, `authentication` or `permission_denied`, missing required credential configuration, or 400 explicitly identifying a rejected API key. Use this class for 402 billing failure |
| `safety` | No System One safety code documented in these sources | HTTP 400 with `error.code` equal to `safety`, `prohibited_content`, `blocklist`, `image_safety` or `content_blocked` |
| `context` | 413 for request size, or 400 with `detail.error_type` = `max_tokens_exceeded`. An explicit Ollama scorer context-limit error also qualifies | 413 or a 400 that explicitly reports exceeding the model's input or context token limit |
| `model_missing` | Ollama's model-specific 404. A Jev 400 or 404 qualifies when its detail explicitly identifies an unknown or unavailable model | Model-specific 404 or `model_not_found`. A generic `not_found` needs a model-specific message |
| `rate_limit` | 429 | 429, including `rate_limit_exceeded`, `quota_exceeded` or `too_many_requests` |
| `overloaded` | 529 and other 5xx unless the body identifies a context error | 5xx such as 503 `service_unavailable` and 504 `deadline_exceeded` |
| `network` | No response due to transport failure, such as DNS failure, connection refusal or a client timeout. Treat HTTP 408 as a retryable timeout | Same transport failures and HTTP 408 |

Keep the HTTP status when available and the machine-readable provider code
when present. Use `detail.error_type` or a validation entry's `type` for
TypeSafe and `error.code` for Google. Keep the code empty for an Ollama
string-only error. Honor a valid `Retry-After` delay or HTTP date on
retryable responses. The evaluator retries `rate_limit`, `overloaded` and
`network` before trying the next model, switches models immediately on
`context` and `model_missing`, and stops on `invalid`, `auth` and `safety`.
[Evaluator fallback policy](../spec/decision-models.md),
[TypeSafe retry guidance](https://help.typesafe.ai/articles/2769560962).

## Tareas que la consumen

- Provider factory and adapters (05, 18, 19) use routes, headers and schemas.
- Model and run output specifications (06, 07) use the normalized fields
  and error mapping.
- Provider, probe and fallback tests (12–15) use the examples and error mapping.
