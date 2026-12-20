# Modelos de decisión: catálogo, contrato y fallback

Fuente: propuesta `aauaa` de ralph (solo configuración y código base) y la doc pública de
cada API, revisada el 2026-12-20.

## Modelos

| Clave | Proveedor | API | Dónde |
|---|---|---|---|
| `jev` | TypeSafe | `typesafe-systemone` (`POST {base_url}/systemone`, Bearer) | nube |
| `gemini-decision` | Google | `google-decisions` (`POST {base_url}/decisions`, `x-goog-api-key`) | nube |
| `nimble` | Ollama | `typesafe-systemone` en `localhost:11434/v1`, sin clave | local |

## Tipos de pregunta

`noul` (P(sí)), `choice` (opción + distribución) y `score` (valor fraccionario + distribución,
2–10 niveles: límite común de Jev y Ollama).

## Confianza

Se recalcula siempre aquí, igual para todos: `noul` `max(p,1−p)`; `choice` `p_max`;
`score` `1 − MAD/MAD_uniforme`. La del proveedor se guarda aparte, solo como dato.

## Fallback (simple)

Por llamada completa: todas las preguntas de un ítem las responde el mismo modelo.

| Clase de error | Acción |
|---|---|
| `rate_limit`, `overloaded`, `network` | reintenta `retries` veces con espera (respeta `retry-after`); después, siguiente modelo |
| `context`, `model_missing` | siguiente modelo sin reintentar |
| `invalid`, `auth`, `safety` | para; otro modelo no lo arreglaría |

Responder con poca confianza **no** activa el fallback. `local_only` exige que toda la
lista sea local; mezclar local y nube exige `allow_cloud = true`. Implementación:
`internal/decision/client.go` (`Chain`).

## Secretos

Solo `api_key_env`. La clave se lee al llamar, nunca se imprime; si falta, el error
nombra la variable.
