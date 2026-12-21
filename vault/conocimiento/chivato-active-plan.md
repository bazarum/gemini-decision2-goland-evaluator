---
name: chivato-active-plan
description: Consult this entry when running ralph-loop chivato on a named plan.
metadata:
  tipo: pitfall
commit: 23a805a
last_sync: 2026-12-20T15:54:34Z
---

# Pass the root plan path to chivato

Run `ralph-loop chivato <root-plan-file>` from the repository root when auditing
a named plan. With no path argument, `chivato` tries to open the default
`plan/plan.md` documented in `CLAUDE.md:74`. If that file is missing, the
command exits with code 2 and prints `Error: prompt file does not exist: plan/plan.md`.

For this plan, use:

```sh
ralph-loop chivato plan/aaaaa-evaluador-pregunta-a-modelos-de-de.md
```

The explicit root path returned exit code 0 and printed
`chivato: no inconsistencies` in both recorded runs.

- Task 01 records the successful run in `plan/aaaaa-evaluador-pregunta-a-modelos-de-de/01.md:51`. Iteration `000006`, lines 201–232, shows the missing default file and the successful retry.
- Task 02 records the successful run in `plan/aaaaa-evaluador-pregunta-a-modelos-de-de/02.md:54`. Iteration `000020`, lines 205–236, shows the same sequence.

The log review covered iterations `000001`–`000021` under
`.ralph/logs/aaaaa-evaluador-pregunta-a-modelos-de-de/`. Iteration `000008`
was missing from the reviewed set, and the review identified no log rotations.
