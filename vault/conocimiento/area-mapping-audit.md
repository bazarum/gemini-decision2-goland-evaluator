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
Assign its only tracked file, `results/.gitkeep`, to `conocimiento` as repository
scaffolding. `.gitignore` exempts that file and ignores generated run outputs.
Use an exact entry for `results/.gitkeep` and omit the `results/` directory
prefix. This gives the placeholder one match and gives generated paths such as
`results/muestra.json` zero matches. The output location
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
| `results/` | Unmapped | Excluido | Omit the directory prefix so generated run outputs stay outside the map |
| `results/.gitkeep` | Unmapped | `conocimiento` | Exact file entry for the tracked placeholder that keeps the output directory in the checkout |
| `vault/conocimiento/` | `conocimiento` | `conocimiento` | Persistent project knowledge |
| `vault/interfaces/` | `interfaces` | `interfaces` | Public interface documentation |
| `vault/spec/` | `spec` | `spec` | Model behavior, output formats and metric definitions |
| `vault/meta/` | Unmapped | `meta` | Vault administration, including `vault/meta/areas.toml` |
| `vault/planes/` | Unmapped | `planes` | Versioned objectives and task plans |

Use exact matches for file entries and directory-prefix matches for entries
ending in `/`. The five `vault/` subtrees in the table cover its tracked contents
without a parent prefix that would match paths in multiple areas.

### Verify an area map

From the repository root, verify the current `vault/meta/areas.toml` with

```sh
go run ./scripts/verify-vault-areas.go
```

To check the proposal or another candidate before updating the current map,
write its assignments under `[areas]` in a separate TOML file and pass that
file with `-map`. A relative path is resolved from the invocation directory.

```sh
go run ./scripts/verify-vault-areas.go -map areas-proposed.toml
```

Omit rows marked `Excluido` from the TOML. For example, omit the `results/`
prefix and keep `results/.gitkeep` as an exact entry under `conocimiento`.

The verifier lists unmapped tracked paths and overlaps separately, with the
matching areas for each overlap. It also checks `results/muestra.json` even
when the file is absent. Verification passes when every tracked path matches
exactly one area and the sample matches zero areas.

## Verification at `a8313f2` (2026-12-20)

The task 17 judge approved the assignments in `vault/meta/areas.toml:2–8`
at `a8313f2` as conforming to the audited mapping. The judge's check exited
with code 0 and printed `Mapa de áreas verificado`. See the verdict in
`plan/aaaaa-evaluador-pregunta-a-modelos-de-de/17.md:40–42`.

The global coverage check (`scripts/verify-vault-areas.go:52–95` at `a8313f2`)
exited with code 1. It found six unmapped tracked files under `scripts/`,
zero overlaps, and zero matches for `results/muestra.json`. The six paths
are the files added since `9c7f094`, listed by
`git diff --name-only 9c7f094 a8313f2 -- scripts/`.

Recheck the tracked inventory and its coverage whenever the revision changes.

## Tareas que la consumen

- [Task 17](../planes/aaaaa-evaluador-pregunta-a-modelos-de-de/stream-1/17.md)
  uses the proposed assignments, including the exact entry for `results/.gitkeep`
  and the exclusion of generated `results/` outputs, when updating and verifying
  `vault/meta/areas.toml`.
