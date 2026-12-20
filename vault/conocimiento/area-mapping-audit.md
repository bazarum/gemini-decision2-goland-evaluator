---
name: area-mapping-audit
description: Consult this audit when updating or verifying the evaluator's vault area map.
metadata:
  tipo: decision
commit: 9c7f094
last_sync: 2026-12-20T15:37:45Z
---

## Pregunta investigada

Which tracked paths should `vault/meta/areas.toml` assign to each area so that
the evaluator's implementation, public CLI and specifications have clear owners?
The audit compares the tracked tree at `9c7f094` with the layout in `CLAUDE.md`
and `README.md` and the documentation under `vault/`.

## Conclusión

`cmd/` was mapped to both `conocimiento` and `interfaces`. Give it to
`interfaces` because it implements the commands, flags and exit behavior
documented in `vault/interfaces/evaluator.md`. `results/` had no area assigned.
Record its exclusion explicitly because it contains generated run outputs.
`.gitignore` ignores the run outputs and exempts `results/.gitkeep`, the only
tracked file in that directory. The output location
is part of the CLI documentation, and output formats and metric definitions
belong in `vault/spec/metrics.md`. Model behavior and fallback rules are defined
in `vault/spec/decision-models.md`.

| Ruta | Current area | Área propuesta | Rationale |
| --- | --- | --- | --- |
| `cmd/` | `conocimiento`, `interfaces` | `interfaces` | Public CLI entry point |
| `internal/` | `conocimiento` | `conocimiento` | Evaluator implementation, including adapters and reporting |
| `configs/` | `spec` | `spec` | Checked-in evaluator settings |
| `datasets/` | `spec` | `spec` | Versioned inputs and expected answers |
| `README.md` | `spec` | `spec` | Project overview, usage and configuration reference |
| `CLAUDE.md` | `spec` | `spec` | Project layout and working rules |
| `go.mod` | `spec` | `spec` | Go module and dependency declarations |
| `go.sum` | `spec` | `spec` | Go dependency checksums |
| `.gitignore` | Unmapped | `conocimiento` | Repository maintenance rules for local files and generated outputs |
| `results/` | Unmapped | Excluded | Generated run output directory, including its tracked placeholder |
| `vault/conocimiento/` | `conocimiento` | `conocimiento` | Persistent project knowledge |
| `vault/interfaces/` | `interfaces` | `interfaces` | Public interface documentation |
| `vault/spec/` | `spec` | `spec` | Model behavior, output formats and metric definitions |
| `vault/meta/` | Unmapped | `meta` | Vault administration, including `vault/meta/areas.toml` |
| `vault/planes/` | Unmapped | `planes` | Versioned objectives and task plans |

Use exact matches for file entries and directory-prefix matches for entries
ending in `/`. The five `vault/` subtrees in the table cover its tracked contents
without a parent prefix that would match paths in multiple areas.

## Tareas que la consumen

- [Task 17](../planes/aaaaa-evaluador-pregunta-a-modelos-de-de/stream-1/17.md)
  uses the proposed assignments and the rationale for excluding `results/`
  when updating and verifying `vault/meta/areas.toml`.
