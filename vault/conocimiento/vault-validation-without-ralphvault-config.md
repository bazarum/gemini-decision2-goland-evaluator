---
name: vault-validation-without-ralphvault-config
description: Consult this entry when gv.py validate exits with code 2 and you need to check one knowledge entry.
metadata:
  tipo: pitfall
commit: 23a805a
last_sync: 2026-12-20T15:55:49Z
---

# Checking one vault entry when Ralph Vault configuration is missing

`gv.py validate` exits with code 2 and reports `no vault config` when the
checkout lacks `vault/.ralphvault/config.json`. It stops before checking any
documents. The configuration path is absent from the tree at `23a805a`.
From the repository root, `git ls-tree 23a805a -- vault/.ralphvault/config.json`
prints no entry for that path.

For a single knowledge entry, run `concilio vault leer conocimiento/<entry>.md`
from the repository root. Verify that it returns the intended document from
the vault snapshot. To inspect the indexed metadata, find the same path in
`concilio vault jerarquia` and check its name and type.

For that file, check that the body is nonempty and that the frontmatter has a
kebab-case `name`, a one-line `description`, and an allowed `metadata.tipo`.
Check the entry's own requirements, such as required headings and valid JSON
when it includes examples. Report the file and the checks performed. A
single-entry result covers only the named document and the checks listed.

The area audit records a successful indexed read and its entry-specific
checks in `plan/aaaaa-evaluador-pregunta-a-modelos-de-de/01.md:44`.
The API reference records scoped validation in
`plan/aaaaa-evaluador-pregunta-a-modelos-de-de/02.md:46` and the reviewer's
document and JSON checks at `plan/aaaaa-evaluador-pregunta-a-modelos-de-de/02.md:50`.
The API reference run called `cmd_validate` with in-memory settings and
limited the document scan to that entry (`000018`, lines 4173–4184).

The log observation covers iterations `000001`–`000021` under
`.ralph/logs/aaaaa-evaluador-pregunta-a-modelos-de-de/`. Iteration `000008`
was missing, and the review identified no log rotations.
