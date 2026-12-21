---
name: api-responses
description: Consultar al interpretar respuestas, tokens, versiones y errores de System One y Google Decisions.
metadata:
  tipo: decision
commit: 00e2a80
last_sync: 2026-12-21T06:16:02Z
---

## Pregunta investigada

¿Qué devuelven `POST {base_url}/systemone` (Jev y Nimble en Ollama local) y
`POST {base_url}/decisions` (Gemini Decision 2), y cómo se trasladan sus
respuestas y errores al contrato del evaluador? El catálogo usa
`TYPESAFE_API_KEY` para Jev y `GEMINI_API_KEY` para Google. Ollama local
funciona sin clave. [Catálogo](../../configs/decisions.toml).

## Conclusión

Las estructuras se verificaron en las referencias públicas y, para Ollama
local, en el código de la versión 0.35.0. Los valores de los ejemplos de
éxito son ilustrativos.

### `typesafe-systemone` · Jev y Ollama local

HTTP 200 devuelve un objeto JSON con `model` (cadena), `answers` (objeto
indexado por las claves de `questions`) y `usage` (objeto con dos enteros).
Cada respuesta lleva `type`. En `noul`, `noul` representa P(sí) entre 0 y 1 y el cuerpo
carece de un campo de confianza. En `choice`, `choice` es la opción ganadora
y `probabilities` contiene una probabilidad por ID de opción. En `score`,
`score` es la media ponderada de los índices desde cero y tanto
`probabilities` como `legend` usan esos índices como claves de cadena.
`legend` reproduce los criterios (cadenas para el evaluador, también
objetos o listas en el esquema de Jev). `choice` y `score` llevan
`confidence` numérica. [OpenAPI de TypeSafe](https://api.typesafe.ai/openapi.json),
[tipos de Ollama v0.35.0](https://github.com/ollama/ollama/blob/v0.35.0/decision/types.go#L37-L72),
[cálculo de respuestas de Ollama v0.35.0](https://github.com/ollama/ollama/blob/v0.35.0/decision/systemone.go#L180-L240).

```json
{
  "model": "jev-1.14.0",
  "answers": {
    "q0": {"type": "noul", "noul": 0.25},
    "q1": {"type": "choice", "choice": "billing", "probabilities": {"billing": 0.9, "support": 0.1}, "confidence": 0.53},
    "q2": {"type": "score", "score": 1.1, "probabilities": {"0": 0.1, "1": 0.7, "2": 0.2}, "legend": {"0": "Normal", "1": "Pronto", "2": "Urgente"}, "confidence": 0.27}
  },
  "usage": {"input_tokens": 240, "output_tokens": 12}
}
```

`usage.input_tokens` y `usage.output_tokens` pasan directamente a los
contadores normalizados. Jev informa ambos y factura los de entrada.
Ollama copia los contadores del motor de puntuación para la llamada
completa. `model` de Jev identifica el modelo que respondió y puede
diferir del alias solicitado. Ollama copia la etiqueta solicitada,
por ejemplo `nimble:9b-q4_K_M`. El evaluador conserva el valor devuelto
en `provider_model`. El esquema de System One carece de un campo adicional
de revisión o digest. [Respuesta de TypeSafe](https://docs.typesafe.ai/api/system-one#response),
[referencia de Ollama](https://docs.ollama.com/api/systemone),
[código de Ollama v0.35.0](https://github.com/ollama/ollama/blob/v0.35.0/decision/systemone.go#L180-L181).

#### Errores de Jev

| HTTP y señal publicada | Cuerpo | Clase del evaluador |
|---|---|---|
| 400 por formato, compresión o validación de aplicación | `{"detail":"…"}` o `{"detail":{…}}`. OpenAPI deja abiertas las propiedades del objeto. | `invalid` |
| 400 con `max_tokens_exceeded` | `{"detail":{"error_type":"max_tokens_exceeded"}}` según la prueba pública citada. La guía oficial publica el código y OpenAPI admite el objeto, sin fijar esa clave. | `context` |
| 401 por credenciales y 402 por saldo agotado | Las referencias citadas publican los estados. El esquema de esos cuerpos queda sin especificar. | `auth` |
| 413 por superar el tamaño del cuerpo | Esquema del cuerpo sin especificar en las referencias citadas. | `context` |
| 415 por codificación no admitida | Esquema del cuerpo sin especificar en las referencias citadas. | `invalid` |
| 422 por fallo de validación | `{"detail":[{"loc":["body","state"],"msg":"Field required","type":"missing"}]}`. Cada entrada admite además `input` (cadena) y `ctx` (objeto) opcionales. | `invalid` |
| 429 por límite de tasa | Esquema del cuerpo sin especificar en las referencias citadas. | `rate_limit` |
| 529 por sobrecarga | Esquema del cuerpo sin especificar en las referencias citadas. | `overloaded` |

Los casos de seguridad y modelo ausente de Jev carecen de un código o
cuerpo específico en estas referencias. [Reglas y errores de TypeSafe](https://docs.typesafe.ai/api/errors),
[OpenAPI de TypeSafe](https://api.typesafe.ai/openapi.json),
[HTTP 402 de TypeSafe](https://help.typesafe.ai/articles/5505198974),
[prueba pública de Jev](https://jevaiguide.com/errors/max-tokens-exceeded/#the-exact-error).

#### Errores de Ollama local

Si el modelo solicitado no está descargado, la búsqueda de la etiqueta
en Ollama v0.35.0 devuelve HTTP 404 y este cuerpo para la etiqueta del
catálogo. La clase es `model_missing`. El manejador de carga también
puede emitir el mismo estado con el texto
`model "nimble:9b-q4_K_M" not found, try pulling it first` en `error`.
Un 404 que identifique la ruta en vez del modelo se clasifica como
`invalid`. [Búsqueda del modelo](https://github.com/ollama/ollama/blob/v0.35.0/server/routes.go#L862-L888),
[errores de carga](https://github.com/ollama/ollama/blob/v0.35.0/server/routes.go#L3218-L3231).

```json
{"error":"model 'nimble:9b-q4_K_M' not found"}
```

| HTTP y señal | Cuerpo | Clase del evaluador |
|---|---|---|
| 400 por JSON, pregunta o modelo incompatible | `error` de tipo cadena con el motivo del fallo. | `invalid` |
| 400 del motor por exceso de tokens | `error` de tipo cadena. Por ejemplo, `prompt 0 requires 16385 context tokens for scoring; model has 16384` según la plantilla de v0.35.0. | `context` |
| 413 por tamaño | `{"error":"request body must not exceed 64 KiB"}` en v0.35.0. La referencia actual publica `{"error":"text and schema must not exceed 64 KiB"}`. | `context` |
| 500 interno o 503 por cola local llena | `error` de tipo cadena. Para 503, v0.35.0 emite `{"error":"server busy, please try again.  maximum pending requests exceeded"}`. | `overloaded` |
| 499 al cancelar la solicitud | `{"error":"request canceled"}` en el manejador de carga de v0.35.0. | `network` si se recibe ese estado. Si se canceló el contexto de la cadena, la cancelación impide continuar con reintentos u otro modelo. |

La referencia de System One también publica 401 y 402 con `error` de
tipo cadena para credenciales o pago (`auth`), aplicables a Ollama Cloud.
La referencia general de Ollama indica 403 de permisos (`auth`), 429
de tasa (`rate_limit`) y 502 de puerta de enlace (`overloaded`), con el
mismo formato general. En el cuerpo local de cadena el código de proveedor
queda vacío. [Referencia de System One](https://docs.ollama.com/api/systemone),
[errores de Ollama](https://docs.ollama.com/api/errors),
[manejador local v0.35.0](https://github.com/ollama/ollama/blob/v0.35.0/server/routes.go#L841-L926),
[cola local v0.35.0](https://github.com/ollama/ollama/blob/v0.35.0/server/sched.go#L89),
[límite del motor v0.35.0](https://github.com/ollama/ollama/blob/v0.35.0/llm/llama_server_score.go#L33-L74).

### `google-decisions` · Gemini Decision 2

HTTP 200 contiene `answers` y `usage`. Cada clave de `answers` coincide
con la clave de la pregunta. Los tres tipos conservan el significado y la
distribución descritos arriba. Google añade `confidence` numérica a
`noul`, devuelve la distribución por opción en `choice` y usa índices
decimales desde cero como claves de `probabilities` y `legend` en
`score`. Las leyendas son cadenas. [Tipos de pregunta de Decisions](https://aistudio.google.com/docs/decisions-api#question-types),
[probabilidades y confianza](https://aistudio.google.com/docs/decisions-api#confidence).

```json
{
  "answers": {
    "q0": {"type": "noul", "noul": 0.25, "confidence": 0.75},
    "q1": {"type": "choice", "choice": "billing", "probabilities": {"billing": 0.9, "support": 0.1}, "confidence": 0.9},
    "q2": {"type": "score", "score": 1.1, "probabilities": {"0": 0.1, "1": 0.7, "2": 0.2}, "legend": {"0": "Normal", "1": "Pronto", "2": "Urgente"}, "confidence": 0.7}
  },
  "usage": {
    "total_input_tokens": 128,
    "input_tokens_by_modality": [{"modality": "text", "tokens": 128}],
    "total_output_tokens": 0,
    "total_tokens": 128
  }
}
```

`usage.total_input_tokens` y `usage.total_output_tokens` se traducen a
`usage.input_tokens` y `usage.output_tokens` del evaluador. El ejemplo
publicado declara cero tokens de salida. `total_tokens` es el total y
`input_tokens_by_modality` desglosa la entrada en objetos con
`modality` (cadena) y `tokens` (entero). El contrato normalizado
conserva los dos contadores principales. La respuesta publicada carece de
`model`, `modelVersion` u otro identificador de revisión. `provider_model`
queda vacío y `gemini-decision-2` identifica el modelo solicitado en el
catálogo. [Ejemplo REST de Decisions](https://aistudio.google.com/docs/decisions-api#quickstart),
[esquema de respuesta](https://aistudio.google.com/docs/decisions-api#request),
[tipos normalizados](../../internal/decision/types.go).

#### Errores de Google

El bloqueo de seguridad del contenido de entrada devuelve HTTP 400 con
`error.code` y `error.message` de tipo cadena. Este es el cuerpo publicado
para `safety`. También se clasifican como `safety` los otros códigos de
bloqueo que enumera Decisions, `prohibited_content`, `blocklist`,
`image_safety` y `content_blocked`. La cadena se detiene y conserva el
código recibido. [Respuesta y bloqueo de seguridad de Decisions](https://aistudio.google.com/docs/decisions-api#request).

```json
{
  "error": {
    "code": "safety",
    "message": "Request blocked due to safety violations (harmful content). Please modify your input and retry."
  }
}
```

Decisions publica HTTP 400 y un mensaje que identifica la regla para
límites y validación de claves del objeto, como los nombres de preguntas
y opciones. Un exceso explícito de la ventana de contexto (262 144 tokens
para la entrada compartida y las preguntas) se clasifica como `context`.
Las claves de objeto inválidas y los demás límites de estructura se
clasifican como `invalid`. La guía no especifica un cuerpo completo ni
códigos estables para esos 400. [Límites de Decisions](https://aistudio.google.com/docs/decisions-api#limits).

La referencia de Interactions publica el cuerpo
`{"error":{"code":"…","message":"…"}}` y los estados de la tabla.
Para Decisions son referencias de clasificación si llegan esas señales.
La documentación específica de `/decisions` consultada no confirma los
cuerpos de esos otros errores. [Errores de Interactions](https://aistudio.google.com/docs/api-errors#api-error-codes),
[formato de Interactions](https://aistudio.google.com/docs/api-errors#error-schema),
[reintentos de Gemini](https://aistudio.google.com/docs/troubleshooting#retry-strategy).

| HTTP y señal de referencia | Clase del evaluador |
|---|---|
| 400 `invalid_request` o `parameter_unknown` y 416 `out_of_range` | `invalid` salvo señal específica previa |
| 401 `authentication`, 402 `payment_required`, 403 `permission_denied` o 400 que identifique credenciales rechazadas o facturación deshabilitada | `auth` |
| 404 `model_not_found` o un mensaje que identifique el modelo ausente | `model_missing` |
| 404 por recurso o ruta sin indicio de modelo ausente | `invalid` |
| 429 `rate_limit_exceeded`, `quota_exceeded` o `too_many_requests` | `rate_limit` |
| 500 `api_error`, 503 `service_unavailable`, 504 `deadline_exceeded` u otros 5xx | `overloaded` como regla general del evaluador |

These synthetic responses illustrate how the local `google-decisions`
adapter classifies two HTTP 400 errors with `error.code` set to
`invalid_request`.

- `Maximum context length is 262144 tokens. The input contains 262145 tokens.`
  yields `context` because the reported input exceeds the context limit.
- `Question 'token' exceeds the maximum number of options.` yields `invalid`
  because the exceeded limit applies to options. `token` is the question name.

[Adapter classifier at `68b92a5`, `internal/decision/google.go:234–316`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/68b92a59441787df54ab01acce81424e4ec35716/internal/decision/google.go#L234-L316).

For a generic HTTP 404, the adapter compares the full model identifier in
the missing-model message with the requested identifier after stripping the
optional `models/` prefix from both. With `gemini-decision-2` requested,
`models/gemini-decision-2 not found` yields `model_missing`, while
`models/custom-gemini-decision-2 not found` names a different model and
yields `invalid`.
[Model identifier matching change at `192eb77`](https://github.com/bazarum/gemini-decision2-goland-evaluator/commit/192eb7701255eaf090289542ff3513f735e3f5af).

### Normalización y efecto en el fallback

`type` pasa a `Answer.Kind`. Se conservan el valor y la distribución
por ID de pregunta. Para `noul` la distribución interna se deriva de
P(sí) y P(no) = 1 − P(sí). Se guarda `confidence` del proveedor en
`provider_confidence` cuando llega, incluido cero. La confianza normalizada
se recalcula con la distribución. `Response.Model` es la clave de catálogo.
[Tipos](../../internal/decision/types.go),
[confianza](../../internal/decision/confidence.go),
[contrato de modelos](../spec/decision-models.md).

Both adapters decode each token count as an optional integer and pass
the two values to `reportedUsage`. An explicit nonnegative count is
available, including `0`. An omitted field, JSON `null`, or a negative
count sets `InputUnknown` or `OutputUnknown` for that direction only.
[Normalized usage at `00e2a80`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/00e2a803358511178939dba01e8c343fe17865f9/internal/decision/types.go#L56-L74),
[System One adapter](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/00e2a803358511178939dba01e8c343fe17865f9/internal/decision/typesafe.go#L220-L249),
[Google Decisions adapter](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/00e2a803358511178939dba01e8c343fe17865f9/internal/decision/google.go#L165-L212).

On a successful probe, `evaluator check` prints `input_tokens=<count>`
and `output_tokens=<count>` independently when each count is available.
It prints an explicit zero and omits the field for an unavailable count.
[Probe output at `00e2a80`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/00e2a803358511178939dba01e8c343fe17865f9/cmd/evaluator/check.go#L82-L88).

The compiled CLI trial used a successful response with zero input tokens
and the output count omitted. The answered attempt in `answers.jsonl`
recorded `input_tokens: 0` and `output_tokens: null`. In `summary.json`,
both the target and its tag breakdown recorded `tokens.input` as `0`
and `tokens.output` as `null`. Each aggregate sums input and output
separately across answered attempts. An unavailable count makes the
total `null` for its direction. [Attempt trace at `00e2a80`](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/00e2a803358511178939dba01e8c343fe17865f9/internal/report/answers.go#L74-L95),
[target and tag breakdown](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/00e2a803358511178939dba01e8c343fe17865f9/internal/report/metrics.go#L113-L139),
[token accumulation](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/00e2a803358511178939dba01e8c343fe17865f9/internal/report/metrics.go#L188-L196),
[unavailable counts in totals](https://github.com/bazarum/gemini-decision2-goland-evaluator/blob/00e2a803358511178939dba01e8c343fe17865f9/internal/report/metrics.go#L256-L262).

La señal específica del cuerpo tiene prioridad sobre el estado genérico.
Se conserva el estado HTTP y, cuando existe, el código de proveedor
(`detail.error_type` o `detail[].type` en Jev y `error.code` en Google).
Un fallo de transporte sin respuesta HTTP, como conexión rechazada o
timeout, se clasifica como `network`. La cadena reintenta `network`,
`rate_limit` y `overloaded` con backoff y el valor de `Retry-After`
cuando esté disponible. Con `context` y `model_missing` pasa al siguiente
modelo de inmediato. Con `invalid`, `auth` y `safety` se detiene.
[Clases de error](../../internal/decision/errors.go),
[política de la cadena](../../internal/decision/client.go).

## Tareas que la consumen

- Los adaptadores System One y Google Decisions (18 y 19) usan los campos
  de respuesta, la procedencia de `provider_model` y las señales de error.
- Los tests de contrato y fallback (12, 14 y 15) usan el 404 de Ollama
  y el 400 de seguridad de Google para comprobar las clases y sus efectos.
- El contrato de modelos y las salidas de `run` (06 y 07) usan la distinción
  entre clave de catálogo, versión devuelta y contadores de uso.
  [Especificación de métricas](../spec/metrics.md).
