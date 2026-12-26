---
name: contar-numeros-b1-b5
description: "Read before writing any count of testdata/: texts, questions, groups, styles, answers and sources, counted on the frozen files."
metadata:
  tipo: evidencia
  marcas:
    - {id: e7b9da814c14, tipo: mencion, loop: 0, fecha: 2026-12-26T12:42:27.759047Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "01"}
  ultima_marca: 2026-12-26T12:42:27.759047Z
  ultimo_uso_loop: 0
---

# What `testdata/` contains

| What | Count |
|---|---|
| Texts in `corpus.jsonl` | 72: 24 `es`, 24 `en`, 24 `go` |
| Questions in `queries.jsonl` | 60: 15 `es-es`, 15 `en-en`, 15 `es-en`, 15 `code` |
| Style | 28 literal, 32 paraphrase |
| Kind | 45 `query`, 15 `code_query` |
| Different answers | 46 |
| Sources of the texts | 19 |
| Files in `sources/` | 22: 4 `es`, 4 `en`, 14 `go`, plus a README |

Counted on commit `f13badc`. The tests in `internal/corpus` and `internal/queries` check the main ones. Method: [count the material first](method-count-material-first.md).
