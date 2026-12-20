# decision-evaluator

App en Go para ejecutar y comparar *decision models* (Gemini Decision 2, Jev, Nimble…),
locales o remotos, con lista de fallback configurable, sobre un dataset JSONL sencillo.

## Estructura

```
cmd/evaluator/        CLI
internal/config/      carga de decisions.toml y evaluation.toml
internal/decision/    contrato, confianza, errores, fallback (Chain), adaptadores
internal/dataset/     lectura del JSONL (context, question, expected)
internal/runner/      ejecución del dataset
internal/report/      métricas y comparativa
configs/              ficheros TOML
datasets/             datasets JSONL
results/              salidas de ejecución (ignoradas por git)
vault/                spec, interfaces, conocimiento y objetivos (ralph/concilio)
```

## Plan paso a paso
1. Modelos a usar: Decision 2, Jev, Nimble.
2. Formato de los dos ficheros TOML con ejemplos para los 3 modelos.
3. Funcionalidad de la app.
4. Dataset de ejemplo (~12 casos: sencillos, complicados y con respuestas falsas).
5. Comparativa con resultados externos.
