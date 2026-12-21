# Que el evaluador pregunte a Jev, Gemini Decision 2 y Nimble y mida si aciertan

El repositorio ya tiene el catálogo, el contrato y el fallback, pero `evaluator run` no
hace nada: faltan los adaptadores HTTP, el runner, el informe y un dataset de verdad.
Este objetivo cierra ese circuito: con las claves exportadas y Ollama arrancado,
`evaluator run` ejecuta el dataset contra los cuatro targets de `configs/evaluation.toml`
y deja en `results/` las respuestas, las métricas y un informe que permite decir, con
datos, qué modelo acierta más, con qué umbral, a qué latencia y a qué coste.

**Estado: listo para lanzar.**

## Evidencia

- `internal/decision/types.go` define `Kind` (`noul`, `choice`, `score`), `Question`,
  `Request`, `Answer`, `Response`, `Usage` y la interfaz `Provider`.
- `internal/decision/client.go` implementa `Chain`, el fallback por llamada completa, con
  la traza `Attempt`; `internal/decision/errors.go` define las clases de error y
  `internal/decision/confidence.go` la confianza común. Tests en `client_test.go`.
- `internal/decision/fake.go` es el proveedor falso en memoria.
- `internal/config` carga y valida `configs/decisions.toml` y `configs/evaluation.toml`
  (`Resolve`, `APIKey`), con tests.
- `internal/dataset` lee y valida el JSONL; `datasets/ejemplo-minimo.jsonl` tiene 3 casos.
- `cmd/evaluator` ofrece `config` y `dataset`; `run` devuelve exit 8 («pendiente»).
- `internal/runner` e `internal/report` están vacíos.
- La spec que manda: `vault/spec/modelos-de-decision.md` y `vault/spec/metricas.md`. La
  interfaz: `vault/interfaces/evaluator.md`.

## APIs (revisadas el 2026-12-20)

| Aspecto | `typesafe-systemone` (Jev, Nimble en Ollama) | `google-decisions` (Gemini Decision 2) |
|---|---|---|
| Endpoint | `POST {base_url}/systemone` | `POST {base_url}/decisions` |
| Auth | `Authorization: Bearer <clave>`; Ollama local sin clave | `x-goog-api-key: <clave>` |
| Contexto | `state`: texto, objeto o array | `input`: texto (un objeto se serializa a JSON en texto) |
| Preguntas | `questions`: mapa id → pregunta | `questions`: mapa id → pregunta |
| Criterio `noul` | `criteria: {"true", "false"}` | `criteria: {"true_description", "false_description"}` |
| Versión que respondió | campo `model` | no la devuelve |
| Uso | `usage.input_tokens`, `output_tokens` | `usage.total_input_tokens`, `total_tokens` |
| Errores | 400, 401, 413, 415, 422, 429, 529 (`retry-after`); Ollama 400/404/413 con `error` | 400 con `error.code` (incluido el bloqueo de seguridad) |

Documentación: <https://docs.typesafe.ai/api/system-one>,
<https://docs.ollama.com/api/systemone>,
<https://aistudio.google.com/docs/decisions-api?codelanguage=rest>. Donde la doc no dé un
ejemplo de respuesta completo, el adaptador se escribe contra el ejemplo publicado más
cercano y el test lo deja grabado como fixture en `internal/decision/testdata/`.

## Qué hay que conseguir

### 1. Adaptador `typesafe-systemone`

- Traduce `Request` al JSON de System One conservando el orden declarado de las preguntas
  (la misma petición produce siempre el mismo JSON).
- Normaliza la respuesta a `Answer`: distribución completa, valor y confianza recalculada
  con `confidence.go`; la del proveedor va a `ProviderConfidence`.
- Clasifica errores por estado **y** cuerpo: 401/403 → `auth`; 400/415/422 → `invalid`;
  413 o `max_tokens_exceeded` → `context`; 404 de Ollama (modelo no descargado) →
  `model_missing`; 429 → `rate_limit`; 529 y 5xx → `overloaded`; timeout y conexión
  rechazada → `network`. Lee `retry-after`.
- Sirve para Jev y para Nimble en Ollama sin cambios: solo cambian `base_url` y la clave.
- Valida límites antes de llamar (niveles de `score` 2–10, opciones, ids).

### 2. Adaptador `google-decisions`

- Mismas obligaciones, con sus nombres de campo: `input`, `true_description`/
  `false_description`, uso con otros nombres, sin versión del modelo.
- El bloqueo de seguridad (400 con su `error.code`) → `safety`.

### 3. Fábrica de proveedores

- Construye un `decision.Target` por cada `config.Resolved`, con su adaptador según `api`,
  la clave leída de `api_key_env` al llamar y las cabeceras declaradas.
- Una clave ausente es error de configuración (exit 4) que nombra la variable.

### 4. Runner (`internal/runner`)

- Para cada target y cada ítem, una llamada con `Chain` (un modelo suelto es una lista de
  uno), con `run.concurrency` ítems en paralelo y `run.timeout` como tope por ítem.
- Determina el acierto: `noul` P(sí) > 0,5 frente a `si`/`no`; `choice` opción ganadora;
  `score` |valor − índice esperado| ≤ `scoring.score_tolerance`.
- Un ítem sin respuesta en todos los modelos no aborta la ejecución: se registra con su
  clase de error y la ejecución termina con exit 1 (`controlled`).

### 5. Informe (`internal/report`)

- Escribe `results/<run.name>/<AAAAMMDD-HHMMSS>/answers.jsonl`, `summary.json` y
  `report.md` según `vault/spec/metricas.md`: acierto, acierto y cobertura por umbral,
  Brier, error de score, latencia p50/p95, tokens y coste, tasa de fallback y modelo que
  respondió, errores por clase, desglose por tag y la detección de `expected_erroneo`.
- **No guarda el contexto enviado ni ninguna clave.**
- `report.md` tiene una tabla comparativa por target lista para pegar en una conversación.

### 6. Orden `evaluator check [target]`

- Una pregunta `noul` trivial a cada modelo de los targets: latencia, versión que
  respondió y tokens. Es la prueba de vida antes de un `run`.

### 7. Dataset de ejemplo `datasets/ejemplo.jsonl`

Una docena de casos en español, con los tres tipos de pregunta (`noul`, `choice`, `score`)
repartidos entre cuatro tipos de caso, al menos dos de cada uno:

| Tipo de caso | Tag | Qué prueba |
|---|---|---|
| Sencillo | `facil` | La respuesta está explícita en el contexto |
| Complicado | `dificil` | Requiere inferencia, negaciones, cálculo o información distractora |
| Premisa falsa | `premisa_falsa` | La pregunta presupone algo que el contexto contradice o no dice; la opción correcta es la que lo rechaza (p. ej. `no_se_sabe`) |
| Respuesta esperada errónea | `expected_erroneo` | `expected` está mal a propósito; `note` explica cuál es la correcta |

- `configs/evaluation.toml` apunta a este dataset.
- Cada caso lleva `note` con la justificación de la respuesta esperada.

### 8. Documentación

- `vault/interfaces/evaluator.md` refleja `run` y `check` con sus salidas y exit codes.
- `README.md` explica cómo preparar las claves, arrancar Ollama con
  `nimble:9b-q4_K_M` y lanzar una evaluación.

## Pruebas

- **Contrato de cada adaptador** con `httptest` y fixtures en `internal/decision/testdata/`:
  JSON enviado (incluidas cabeceras de auth), normalización de la respuesta y cada clase
  de error, incluidos el 404 de Ollama y el bloqueo de seguridad de Google.
- **Orden:** la misma petición produce el mismo JSON byte a byte.
- **Política:** una lista `local_only` cuyo modelo no responde falla sin llamar a la nube.
- **Fallback extremo a extremo:** con `httptest`, el primer servidor devuelve 529 y el
  segundo responde; el informe cuenta ese ítem como fallback.
- **Runner e informe:** con `decision.Fake`, los aciertos, la curva por umbral, el Brier
  y la detección de `expected_erroneo` dan los valores esperados.
- **Secretos:** ni `answers.jsonl` ni los errores contienen el valor de una clave de prueba.
- **Dataset:** `evaluator dataset` valida `datasets/ejemplo.jsonl` sin errores.
- **Ninguna llamada real a red en `go test`.**
- **Prueba manual** (fuera de los gates): `evaluator check` y `evaluator run` con las
  claves reales y Nimble en local.
- **Cierre:** `go build ./...`, `go vet ./...` y `go test ./...` en verde.

## Fuera de alcance

- Entradas de imagen, audio o PDF, y el tipo `box` de Jev.
- Arrancar o instalar Ollama o descargar modelos.
- Mammoth-1 y otros modelos locales grandes.
- Integración con ralph, concilio o MOTAAL.
- La comparativa con resultados externos: se hará después a partir de `report.md`.

## Decisiones tomadas (20-12-2026)

- Tres modelos: Jev (`jev-1.14.0`), Gemini Decision 2 (`gemini-decision-2`) y Nimble
  (`nimble:9b-q4_K_M` en Ollama local).
- Dos ficheros TOML: `decisions.toml` (proveedores, modelos, fallback) y
  `evaluation.toml` (ejecución).
- Confianza de `choice` = `p_max`; de `noul` = `max(p, 1−p)`; de `score` = `1 − MAD/MAD_uniforme`.
- El fallback solo se activa cuando el modelo no puede responder; la baja confianza es un dato.
- Claves solo por variable de entorno.
- El dataset de ejemplo cubre cuatro tipos de caso: fácil, difícil, premisa falsa y
  respuesta esperada errónea.
