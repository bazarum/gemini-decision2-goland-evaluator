---
name: decision-target-wiring
description: Consult this entry for target construction, adapter configuration at call time, and validation before each model call.
metadata:
  tipo: decision
commit: fa0d0b3
last_sync: 2026-12-21T05:36:21Z
---

# Wiring resolved models into decision targets

`decision.TargetFromResolved` selects the adapter for `Target.Impl` from
`config.Resolved.Provider.API`. For `config.APITypeSafe` (`typesafe-systemone`),
the factory calls the internal `newTypeSafe` constructor with `Resolved.Provider`
and `Resolved.Model.MaxInputTokens`. The limit belongs to the resolved catalog
alias, so aliases for the same remote model can have different limits. For
`config.APIGoogle` (`google-decisions`), the factory calls `NewGoogle`. For any
other API, it returns a zero `decision.Target` and an error that names the
unsupported API value.
[Factory at `fa0d0b3`, lines 10–17](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/fa0d0b377b29884f13c6e4cd8340272866268e73/internal/decision/factory.go#L10-L17).

| Target field | Source in `config.Resolved` | Meaning |
| --- | --- | --- |
| `Name` | `Name` | Model key in the catalog |
| `Provider` | `ProviderName` | Provider key in the catalog |
| `Model` | `Model.Model` | Model ID sent to the provider |
| `Timeout` | `Timeout` | Resolved timeout, copied unchanged |
| `Retries` | `Retries` | Resolved retry count, copied unchanged |

Both adapters retain the full `config.Provider`, including `BaseURL`,
`APIKeyEnv`, and `Headers`. The factory and constructors do no environment
lookups or HTTP requests. [Factory](../../internal/decision/factory.go),
[TypeSafe adapter](../../internal/decision/typesafe.go),
[Google adapter](../../internal/decision/google.go),
[Configuration types and resolution](../../internal/config/decisions.go).

## TypeSafe input token limit

The public `NewTypeSafe(config.Provider) Provider` constructor keeps its
signature and passes zero as the configured limit, which skips the token-budget
check. With a positive limit, `Decide` estimates one token per four bytes of the
complete serialized JSON request body, rounded up. An estimate equal to the
limit passes the check. A larger estimate returns `ClassContext` before the
POST, and `Chain` moves to the next target without retrying the current target.
[TypeSafe limit at `fa0d0b3`, lines 30–55](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/fa0d0b377b29884f13c6e4cd8340272866268e73/internal/decision/typesafe.go#L30-L55),
[Chain fallback at `fa0d0b3`, lines 101–113](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/fa0d0b377b29884f13c6e4cd8340272866268e73/internal/decision/client.go#L101-L113).

## Adapter responsibilities at call time

The approved contract assigns each adapter two responsibilities when building
a request. It applies the configured `Headers` to the outgoing request while
leaving the configuration map untouched, and it calls `config.Provider.APIKey()`
to read the key at call time.

At the `4af742a` baseline, `evaluator run` prepares runner targets and report
input, then returns through the CLI stub. The credential handling below is
the end-to-end contract for `run` at that baseline.
[CLI stub, lines 92–124](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/4af742aeebdee0be4b463532664da218b1b7ee6d/cmd/evaluator/main.go#L92-L124).

When `api_key_env` is omitted, `config.Provider.APIKey()` returns an empty
string and a nil error. The adapter enforces whether its provider requires a
key and returns `auth` if a provider that requires a key omits `api_key_env`.
When a configured variable for a required key is unset or empty, the call
fails with `auth` before sending an HTTP request. The public interface
excludes API key values from logs and error messages.
[Key lookup, lines 165–175](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/f858a41b3647b28af88bd90c34db55989e11dd51/internal/config/decisions.go#L165-L175),
[Secrets contract, lines 111–121](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/53b2eb021f334ec8468832ae6d1084c0546e95d4/vault/spec/decision-models.md#L111-L121),
[Public `run` guarantees and exit codes, lines 66–86](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/4af742aeebdee0be4b463532664da218b1b7ee6d/vault/interfaces/evaluator.md#L66-L86).

When `evaluator run` selects a Google target, `TestRunMissingKeyConfig`
requires exit code `4` if the provider omits the required `api_key_env`
declaration. Stderr must identify the provider and the `api_key_env` field.
`evaluator run` treats an unset or empty required variable as an environment
failure with exit code `5`. `TestRunMissingKeyEnv` covers the unset case and
requires stderr to name the variable. Both tests require zero HTTP requests.
[CLI credential assertions at `71e6285`, lines 31–57](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/71e628567e27df7699f09e15c8ccb9cc02b736e3/cmd/evaluator/fallback_e2e_test.go#L31-L57).

An upstream `auth` rejection stops fallback for the item–target pair and
follows the pair failure path. `answers.jsonl` retains the item ID and the
normalized `auth` class in the attempt trace for that failed pair. Output
artifacts omit the sent context, request state, credentials, and free-text
errors.
[Error classification, lines 52–55](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/53b2eb021f334ec8468832ae6d1084c0546e95d4/vault/spec/decision-models.md#L52-L55),
[Fallback rules, lines 77–81](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/53b2eb021f334ec8468832ae6d1084c0546e95d4/vault/spec/decision-models.md#L77-L81),
[Output privacy and item IDs, lines 8–22](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/80315f76bb4351a98536737da272819e3b77e66b/vault/spec/metrics.md#L8-L22),
[Failed rows and attempt traces, lines 54–70](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/80315f76bb4351a98536737da272819e3b77e66b/vault/spec/metrics.md#L54-L70).

`TestFactoryChainRedactsAuthError` constructs a TypeSafe target with the key
variable unset, sets a dummy value, then calls `Chain.Decide`. The server
checks that `Authorization` carries the newly set key as a bearer token and
returns HTTP `401` with a body that repeats the key it received. The test
requires an error of class `auth` and checks that the dummy value is absent
from the error text and every recorded attempt.
[Chain assertions at `71e6285`, lines 68–131](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/71e628567e27df7699f09e15c8ccb9cc02b736e3/internal/decision/factory_test.go#L68-L131).

See the project working rules for provider assignments and credential handling,
and the API reference for HTTP routes, authentication headers, and payloads.
[CLAUDE.md](../../CLAUDE.md#working-rules), [Decision APIs](decision-apis.md).

## Pre-call validation during fallback

Before sending the full `decision.Request`, validate it against the selected
model's `Capabilities`. Revalidate the full request for every model reached
through fallback. Apply positive `MaxOptions` to each `choice` question,
positive `MaxLevels` to each `score` question, positive `MaxQuestions` to the
total question count, and positive `MaxInputTokens` to the estimated tokens
for the entire input, including shared state, question instructions, and
criteria. Use the lower of the configured `max_input_tokens` and the
adapter-known input limit when both are positive. If only one is positive,
use that limit.
[Pre-call validation at `53b2eb0`, lines 24–43](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/53b2eb021f334ec8468832ae6d1084c0546e95d4/vault/spec/decision-models.md#L24-L43).

An estimate above the effective token limit yields `context`, so the chain
can try the next model without retrying the current one. An unsupported
question kind, malformed structure, or out-of-range question, option, or
level count yields `invalid` and stops the chain.

At `68b92a5`, the `gemini-decision` alias sets `max_input_tokens = 262144`.
`TargetFromResolved` passes only `r.Provider` to `NewGoogle`, leaving the
alias limit unavailable to the adapter. Google `Decide` encodes and sends
the POST without checking the request against that configured budget.
[Catalog, line 46](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/68b92a59441787df54ab01acce81424e4ec35716/configs/decisions.toml#L46),
[Factory, lines 7–17](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/68b92a59441787df54ab01acce81424e4ec35716/internal/decision/factory.go#L7-L17),
[Google constructor and request path, lines 32–85](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/68b92a59441787df54ab01acce81424e4ec35716/internal/decision/google.go#L32-L85).

## Verification and history

- The December 20, 2026 skeleton at `9b35167` had two `Decide` stubs that
  panicked with `no implementado`. On the same day, `5d4362a` implemented
  TypeSafe `Decide`. On December 21, `fa0d0b3` added the configured input limit.
  [TypeSafe implementation at `5d4362a`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/5d4362ae7ec2145adcc80e1ada183e534d5757d6/internal/decision/typesafe.go).
- The local `httptest` check for `fa0d0b3` confirmed zero POSTs above the
  limit, fallback without retry to a second alias of the same model, and
  acceptance at the limit.
- The contract is `vault/spec/decision-models.md` at `53b2eb0`.
  [Pre-call validation, lines 24–43](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/53b2eb021f334ec8468832ae6d1084c0546e95d4/vault/spec/decision-models.md#L24-L43),
  [fallback, lines 73–81](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/53b2eb021f334ec8468832ae6d1084c0546e95d4/vault/spec/decision-models.md#L73-L81).
- The implementation plan records the call-time contract and its acceptance in
  `plan/aaaaa-evaluador-pregunta-a-modelos-de-de/05.md`, lines 28–29, 46, and 55.
- The three credential tests were expected to fail against the skeleton at
  `71e6285`. The two CLI cases reached the stub and got exit code `8` with
  `not implemented` on stderr. The chain case reached the TypeSafe `Decide`
  stub and panicked with `no implementado`. The local review record is
  `plan/aaaaa-evaluador-pregunta-a-modelos-de-de/15.md:51–52`.
