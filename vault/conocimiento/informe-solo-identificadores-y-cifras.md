---
name: informe-solo-identificadores-y-cifras
description: "Read before adding anything to the bench report or its output: only identifiers and figures, never texts, titles, questions or file names (B4)."
metadata:
  tipo: decision
  marcas:
    - {id: aa367bfa0128, tipo: mencion, loop: 0, fecha: 2026-12-26T13:32:03.127935Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "11"}
  ultima_marca: 2026-12-26T13:32:03.127935Z
  ultimo_uso_loop: 0
---

# The report has identifiers and figures only

- `results.json` and `summary.md` have question identifiers, ranks and figures. Never texts, titles, questions, file names or the path of `-data`.
- Errors name the batch and the identifiers of its texts, never their content.
- A private collection can still give things away through its question identifiers, so only totals are published from it (spec 06).

Test: `TestBenchOwnCollection` looks for a title, a text, a question and the path in every file under `-out`.
