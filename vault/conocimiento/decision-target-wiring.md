---
name: decision-target-wiring
description: Consult this entry when tracing how resolved catalog models become decision targets or deciding where adapters apply request configuration.
metadata:
  tipo: decision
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

## Verification

- The four source files linked above were inspected in the tree at `9b35167`.
- The implementation plan records the call-time contract and its acceptance in
  `plan/aaaaa-evaluador-pregunta-a-modelos-de-de/05.md`, lines 28–29, 46, and 55.
