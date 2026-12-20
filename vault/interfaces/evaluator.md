# Interfaz pública de `evaluator`

| Orden | Qué hace | Salida | Exit |
|---|---|---|---|
| `evaluator config [-decisions F] [-eval F]` | Valida los dos TOML y muestra cada target resuelto | stdout | 0, 4 |
| `evaluator dataset [-eval F]` | Valida el JSONL de `run.dataset` | stdout | 0, 4 |
| `evaluator run [-decisions F] [-eval F]` | Ejecuta el dataset contra los targets (pendiente) | `results/…` | 0, 1, 4, 5 |

Por defecto: `-decisions configs/decisions.toml`, `-eval configs/evaluation.toml`.
