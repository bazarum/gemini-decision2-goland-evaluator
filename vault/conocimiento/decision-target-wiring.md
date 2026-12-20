---
name: decision-target-wiring
description: Consult this entry for target construction, adapter configuration at call time, and validation before each model call.
metadata:
  tipo: decision
commit: 53b2eb0
last_sync: 2026-12-20T16:22:11Z
---

# Wiring resolved models into decision targets

`decision.TargetFromResolved` selects the adapter for `Target.Impl` from
`config.Resolved.Provider.API`. `config.APITypeSafe` (`typesafe-systemone`)
selects `NewTypeSafe`, and `config.APIGoogle` (`google-decisions`) selects
`NewGoogle`. For any other API, the factory returns a zero `decision.Target`
and an error that names the unsupported API value.

| Target field | Source in `config.Resolved` | Meaning |
| --- | --- | --- |
| `Name` | `Name` | Model key in the catalog |
| `Provider` | `ProviderName` | Provider key in the catalog |
| `Model` | `Model.Model` | Model ID sent to the provider |
| `Timeout` | `Timeout` | Resolved timeout, copied unchanged |
| `Retries` | `Retries` | Resolved retry count, copied unchanged |

Both constructors retain the full `config.Provider`, including `BaseURL`,
`APIKeyEnv`, and `Headers`. The factory and constructors do no environment
lookups or HTTP requests. [Factory](../../internal/decision/factory.go),
[TypeSafe adapter](../../internal/decision/typesafe.go),
[Google adapter](../../internal/decision/google.go),
[Configuration types and resolution](../../internal/config/decisions.go).

## Adapter responsibilities at call time

The approved contract assigns each adapter two responsibilities when building
a request. It applies the configured `Headers` to the outgoing request while
leaving the configuration map untouched, and it calls `config.Provider.APIKey()`
to read the key at call time. In the verified tree at `9b35167`, both `Decide`
methods are stubs that panic with `no implementado`.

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
use that limit. See the [detailed pre-call checks](../spec/decision-models.md#pre-call-validation).

An estimate above the effective token limit yields `context`, so the chain
can try the next model without retrying the current one. An unsupported
question kind, malformed structure, or out-of-range question, option, or
level count yields `invalid` and stops the chain.

## Verification

- The contract is `vault/spec/decision-models.md` at `53b2eb0`.
  [Pre-call validation, lines 24–43](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/53b2eb021f334ec8468832ae6d1084c0546e95d4/vault/spec/decision-models.md#L24-L43),
  [fallback, lines 73–81](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/53b2eb021f334ec8468832ae6d1084c0546e95d4/vault/spec/decision-models.md#L73-L81).
- The four source files linked above were inspected in the tree at `9b35167`.
- The implementation plan records the call-time contract and its acceptance in
  `plan/aaaaa-evaluador-pregunta-a-modelos-de-de/05.md`, lines 28–29, 46, and 55.
