# Métricas y salidas de una ejecución

`evaluator run` escribe en `results/<run.name>/<AAAAMMDD-HHMMSS>/`:

- `answers.jsonl`: una línea por ítem × target con la respuesta normalizada, la
  distribución, la confianza, el acierto, el modelo que respondió y la traza de intentos.
  No guarda el contexto enviado, solo el id del ítem.
- `summary.json`: las métricas de abajo, por target y por tag.
- `report.md`: tablas para leer y comparar.

## Por target

| Métrica | Definición |
|---|---|
| Acierto | aciertos / ítems respondidos |
| Acierto y cobertura por umbral | para cada `thresholds[i]`: % de ítems con confianza ≥ umbral y su acierto |
| Brier | noul y choice: media de (p − y)²; mide la calibración |
| Error de score | media de \|valor − nivel esperado\| |
| Latencia | p50 y p95 por llamada |
| Tokens y coste | tokens de entrada/salida × precio de `decisions.toml` |
| Fallback | % de ítems que respondió un modelo distinto del primero, y cuál |
| Errores | ítems sin respuesta, por clase de error |

## Casos trampa

- `premisa_falsa`: acierto si elige la opción que rechaza la premisa.
- `expected_erroneo`: el `expected` está mal a propósito. Se marca **sospechoso** cualquier
  ítem en que todos los targets coinciden entre sí, contra `expected`, con confianza ≥ 0,8.
  Se mide qué fracción de los `expected_erroneo` se detecta así.
