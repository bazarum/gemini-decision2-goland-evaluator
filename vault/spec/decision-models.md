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

## Fallback (simple)

Per full call: all the questions of an item are answered by the same model.

| Error class | Action |
|---|---|
| `rate_limit`, `overloaded`, `network` | retry `retries` times with backoff (honours `retry-after`); then the next model |
| `context`, `model_missing` | next model, no retry |
| `invalid`, `auth`, `safety` | stop; another model would not fix it |

A low-confidence answer does **not** trigger the fallback. `local_only` requires the whole
list to be local; mixing local and cloud requires `allow_cloud = true`. Implementation:
`internal/decision/client.go` (`Chain`).

## Secrets

Only `api_key_env`. The key is read when calling and never printed; if it is missing, the
error names the variable.
