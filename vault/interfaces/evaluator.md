# Public interface of `evaluator`

| Command | What it does | Output | Exit |
|---|---|---|---|
| `evaluator config [-decisions F] [-eval F]` | Validates both TOML files and shows each resolved target | stdout | 0, 4 |
| `evaluator dataset [-eval F]` | Validates the JSONL at `run.dataset` | stdout | 0, 4 |
| `evaluator run [-decisions F] [-eval F]` | Runs the dataset against the targets (pending) | `results/…` | 0, 1, 4, 5 |

Defaults: `-decisions configs/decisions.toml`, `-eval configs/evaluation.toml`.
