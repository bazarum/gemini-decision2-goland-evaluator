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

1. Choose the map to evaluate. For the current configuration, read the
   `[areas]` entries in `vault/meta/areas.toml`. For the proposal, use the
   proposed area column above. A row marked as excluded (such as `results/`)
   contributes no area assignment. Evaluate any explicit file entries under
   that directory normally.
2. From the repository root, run `git ls-files -z` and read the NUL-delimited
   list of tracked paths. For each path, collect all distinct matching areas
   using the exact-file and directory-prefix rules above. Check every area
   before counting the matches.
3. Report unmapped paths (zero matching areas) separately from overlaps (two
   or more matching areas). List all matching areas for each overlap. The
   tracked-path check passes when both lists are empty. When checking the
   proposal, tracked files under `cmd/` should resolve only to `interfaces`,
   and `results/.gitkeep` should resolve only to `conocimiento`.
4. Separately, apply the same matching rules to the sample generated path
   `results/muestra.json`. This check passes only when the path resolves to
   zero areas. Test the path directly, even if the file has never been created.

## Tareas que la consumen

- [Task 17](../planes/aaaaa-evaluador-pregunta-a-modelos-de-de/stream-1/17.md)
  uses the proposed assignments, including the exact entry for `results/.gitkeep`
  and the exclusion of generated `results/` outputs, when updating and verifying
  `vault/meta/areas.toml`.
