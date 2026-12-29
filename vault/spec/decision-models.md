# Decision models: catalog, contract and fallback

Sources: ralph's `aauaa` proposal (configuration and Go base code only) and each API's
public documentation, reviewed on 2026-12-20.

## Models

| Key | Provider | API | Where |
|---|---|---|---|
| `jev` | TypeSafe | `typesafe-systemone` (`POST {base_url}/systemone`, Bearer) | cloud |
| `gemini-decision` | Google | `google-decisions` (`POST {base_url}/decisions`, `x-goog-api-key`) | cloud |
| `nimble` | Ollama | `typesafe-systemone` at `localhost:11434/v1`, no key | local |

## Question kinds

`noul` (P(yes)), `choice` (option + distribution) and `score` (fractional value +
distribution, 2–10 levels: the common limit of Jev and Ollama).

## Confidence

Always recomputed here, the same for every provider: `noul` `max(p, 1−p)`; `choice` `p_max`;
`score` `1 − MAD/MAD_uniform`. The provider's own confidence is kept separately, as data only.

## Pre-call validation

Validate the entire `Request` against the selected model's `Capabilities`
before sending it. Repeat the check for each model reached through fallback.
Apply a capability limit when a positive value is known. A configured
`max_input_tokens` supplies a model-specific input limit. If the adapter
also knows a lower limit, use the lower value as `MaxInputTokens`.

| Field | Check before sending |
|---|---|
| `MaxOptions` | Each `choice` question has at least two options and stays within the model's maximum. |
| `MaxLevels` | Each `score` question has 2–10 levels ordered from lowest to highest and stays within the model's maximum. |
| `MaxQuestions` | A call contains at least one question and stays within the model's maximum. |
| `MaxInputTokens` | Check the estimated input tokens for the full call, including the shared state, question instructions and criteria. Reject an estimate above the limit. The provider can still report a context failure after counting the input. |

`noul` takes optional true and false criteria. The option and level limits
apply only to `choice` and `score`, respectively. Return `invalid` for an
unsupported question kind, malformed structure or a question, option or
level count outside its allowed range. Return `context` for an input that
exceeds the token budget so the chain can try a model with a larger window.

## Error classification

Adapters return a `decision.Error`. Classify a recognized body code or an
explicit provider message before falling back to the HTTP status. A generic
code such as Google's `invalid_request` or `not_found` leaves room for a
more specific message identifying the cause.

| Class | Body signal | HTTP or transport fallback |
|---|---|---|
| `invalid` | Malformed input, invalid question or option keys, or generic Google `invalid_request`, `parameter_unknown` or `out_of_range`. | 400, 415, 416 or 422. A 404 without evidence that the model is missing also belongs here. Use `invalid` for other unclassified HTTP errors. |
| `auth` | Google `authentication`, `payment_required` or `permission_denied`, or an explicit message identifying rejected credentials or disabled billing. A missing required key is also `auth`. | 401, 402 or 403, including Jev's 402 for exhausted credits. |
| `safety` | Google Decisions HTTP 400 with `error.code` set to `safety`, `prohibited_content`, `blocklist`, `image_safety` or `content_blocked`. | A safety block requires a body signal. |
| `context` | TypeSafe `detail.error_type` set to `max_tokens_exceeded`, or an explicit token or context limit message from Google or the Ollama scorer. | 413 for an oversized request. |
| `model_missing` | Google `model_not_found`, or a body that explicitly identifies the requested model as missing or unavailable. This includes Ollama's HTTP 404 with a string `error` such as `model 'nimble:9b-q4_K_M' not found` when the tag has not been downloaded. | A 404 belongs here only with a model-specific signal. |
| `rate_limit` | Google `rate_limit_exceeded`, `quota_exceeded` or `too_many_requests`. | 429. |
| `overloaded` | Google `api_error`, `service_unavailable` or `deadline_exceeded`. | 5xx, including TypeSafe 529 and Ollama 503 for a full queue. |
| `network` | Transport failures such as a DNS error, connection refusal or client timeout before a response arrives. | HTTP 408 or Ollama 499. Cancellation of the chain's context stops retries and fallback. |

Set `Status` from the HTTP response when available. Set `Code` from
TypeSafe's `detail.error_type` or a validation entry's `type`, or from
Google's `error.code`. A string-only Ollama error leaves `Code` empty.
On retryable errors, convert a valid `Retry-After` delay or HTTP date to
a duration in `RetryAfter`. The Google Interactions codes in the table
serve as classification rules when they appear in a Decisions response.
See [provider HTTP contracts](../conocimiento/decision-apis.md)
and [published error bodies](../conocimiento/api-responses.md) for the
evidence behind these mappings.

## Fallback (simple)

Per full call: all the questions of an item are answered by the same model.

| Error class | Action |
|---|---|
| `rate_limit`, `overloaded`, `network` | retry `retries` times with backoff (honours `retry-after`); then the next model |
| `context`, `model_missing` | next model, no retry |
| `invalid`, `auth`, `safety` | stop; another model would not fix it |

A low-confidence answer does **not** trigger fallback. Catalog validation
uses each model's provider `local` flag and checks the entire list before
making any calls. A list with `local_only = true` is invalid if it contains
any cloud model, even with `allow_cloud = true`. A valid local-only list
never calls the cloud and fails if every local model fails. A list mixing
local and cloud models is invalid unless `allow_cloud = true`. A cloud-only
list can omit `allow_cloud`. [`Chain`](../../internal/decision/client.go)
consumes the validated order.

## Provider factory

`TargetFromResolved` selects the adapter using the resolved provider's
`api` field and rejects unsupported values. The adapter combines `base_url`
with its endpoint path, sets `Content-Type: application/json`, applies the
provider's configured `headers` and uses the API's authentication header
with the key read through `api_key_env`.

| `api` | Adapter | Request and authentication |
|---|---|---|
| `typesafe-systemone` | `NewTypeSafe` | `POST {base_url}/systemone` with `Authorization: Bearer` when a key is configured. Ollama reuses this adapter with its local `base_url` and omits the authentication header. |
| `google-decisions` | `NewGoogle` | `POST {base_url}/decisions` with `x-goog-api-key`. |

The resulting target carries the catalog name, provider model ID, timeout
and retry count. Callers use `Provider.Decide` with the normalized `Request`
and receive a normalized `Response`. Routing and wire formats stay inside
the adapters. [Factory](../../internal/decision/factory.go),
[normalized types](../../internal/decision/types.go).

## Secrets

`api_key_env` stores only the environment variable's name, for example
`api_key_env = "TYPESAFE_API_KEY"`. At each call, the adapter uses
`config.Provider.APIKey` to read that variable. An unset or empty variable
fails before the HTTP request with an `auth` error that names the variable,
for example `missing environment variable TYPESAFE_API_KEY`. Omit the field
for a provider that needs no key, such as local Ollama. A provider requiring
a key fails with `auth` if `api_key_env` is missing. Use the value only in
the outgoing authentication header. Its value never appears in configuration,
logs, error messages, attempt traces or reports.
