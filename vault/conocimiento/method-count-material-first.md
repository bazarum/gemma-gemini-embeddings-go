---
name: method-count-material-first
description: "Read before fixing quantities in a task that uses frozen material (testdata/, sources): count what is really there first."
metadata:
  lecturas: 3
  ultima_lectura: 2026-12-26T12:41:21.44669Z
  tipo: pitfall
  marcas:
    - {id: f0ef4e214c5c, tipo: mencion, loop: 0, fecha: 2026-12-26T10:43:36.855651Z, objetivo: build-the-embeddings-search-example-buil, tarea: "06"}
  ultima_marca: 2026-12-26T10:43:36.855651Z
  ultimo_uso_loop: 0
---

# Count the material before fixing quantities

The task for the collection asked for 24 + 24 article excerpts and 24 functions. The frozen sources had 4 articles per language and 14 Go files with 62 functions. The numbers only worked once each source could give several pieces.

1. Count in your own branch what the material really has. Do not inherit a figure from another task.
2. Count what you are going to require: not only files, but also words per article or whole functions.
3. If there is less than expected, change how the material is cut. Never write or download more: `AGENTS.md` forbids it for `testdata/corpus.jsonl`.
