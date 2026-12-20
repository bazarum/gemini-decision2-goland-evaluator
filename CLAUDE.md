# decision-evaluator: instrucciones del proyecto

App de línea de órdenes en Go que pregunta a **modelos de decisión** (Jev de TypeSafe,
Gemini Decision 2 de Google y Nimble en Ollama local), con listas de fallback, sobre un
dataset JSONL, y mide si aciertan. Se desarrolla con `ralph-loop` y `concilio`.

## Estado del repositorio

Un único módulo Go (`github.com/juantomas/decision-evaluator`).

- `cmd/evaluator`: el binario (`config`, `dataset`, `run`).
- `internal/decision`: contrato normalizado, confianza, clases de error, fallback (`Chain`) y proveedor falso.
- `internal/config`: carga y valida `decisions.toml` y `evaluation.toml`.
- `internal/dataset`: lectura y validación del JSONL.
- `internal/runner`, `internal/report`: ejecución y métricas.
- `internal/exitcode`: códigos de salida.
- `configs/`: los dos TOML. `datasets/`: los JSONL. `results/`: salidas, no se versionan.
- `vault/`: conocimiento del proyecto (`spec/`, `conocimiento/`, `interfaces/`, `planes/`).

## Reglas de trabajo

- La spec manda: `vault/spec/modelos-de-decision.md` (catálogo, contrato, fallback) y
  `vault/spec/metricas.md` (salidas y métricas). Si cambia el comportamiento, actualiza la spec en el mismo cambio.
- La superficie pública del binario (órdenes, flags, salidas) se documenta en
  `vault/interfaces/evaluator.md`.
- Un adaptador por API (`typesafe-systemone`, `google-decisions`) dentro de `internal/decision`;
  el resto del código no sabe qué proveedor hay detrás. Nimble usa el adaptador de TypeSafe con otra `base_url`.
- **Secretos:** solo `api_key_env` en el TOML. La clave se lee al llamar y nunca se imprime,
  ni en logs, ni en `answers.jsonl`, ni en errores.
- **Nunca a la nube sin configurarlo:** una lista `local_only` jamás llama a un proveedor de
  nube; una lista que mezcla exige `allow_cloud = true`.
- El fallback solo se activa cuando un modelo **no puede responder**. Una respuesta con poca
  confianza es un dato, no un fallo.
- No se guarda el contexto enviado en los resultados, solo el id del ítem.
- Exit codes desde `internal/exitcode`, misma tabla que ralph: `0 success`, `1 controlled`,
  `2 usage`, `4 config`, `5 environment`, `7 inconsistent`, `8 internal`. Sin literales en `cmd/`.
- El plan nunca se sube a git: `plan/` está ignorado. Lo que deba perdurar va a `vault/conocimiento/`.
- Los objetivos para el concilio viven en `vault/planes/objetivos/`.

## Comandos canónicos

- Build: `go build ./...`
- Análisis: `go vet ./...`
- Tests: `go test ./...`. **Ninguna llamada real a red en `go test`**: usa `decision.Fake` o `httptest`
  con respuestas grabadas.
- Validar configuración: `go run ./cmd/evaluator config`
- Validar dataset: `go run ./cmd/evaluator dataset`
- Prueba manual con modelos reales (opt-in, no forma parte de los gates): exporta
  `TYPESAFE_API_KEY` y `GEMINI_API_KEY`, arranca Ollama con `nimble:9b-q4_K_M` y ejecuta
  `go run ./cmd/evaluator run`.

Cierre de cualquier tarea: `go build ./...`, `go vet ./...` y `go test ./...` en verde.

## Con ralph y concilio

- Las skills se consultan con `ralph-loop skills ralph [acción]` y `concilio skills concilio [acción]`.
- Plan por defecto: `plan/plan.md`; tareas en `plan/plan/NN.md`. Fase 0 con `ralph-loop fase0`.
- `vault/meta/areas.toml` mapea rutas del repo a áreas del vault.
