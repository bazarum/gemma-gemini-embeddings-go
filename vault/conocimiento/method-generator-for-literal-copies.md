---
name: method-generator-for-literal-copies
description: "Read when producing material copied word for word from source files: use a program that only slices them."
metadata:
  tipo: metodologia
  marcas:
    - {id: 270d3dedbca1, tipo: mencion, loop: 0, fecha: 2026-12-26T10:44:55.217143Z, objetivo: build-the-embeddings-search-example-buil, tarea: "06"}
  ultima_marca: 2026-12-26T10:44:55.217143Z
  ultimo_uso_loop: 0
---

# A generator for literal copies

`testdata/corpus.jsonl` only holds text copied word for word from `testdata/sources/`. Copying by hand makes that depend on discipline.

1. The program reads the sources and slices them. It contains no text of its own.
2. It cuts at paragraph or function limits, by rule and not by taste, and excerpts do not overlap.
3. The same sources always give the same result.
4. A test still checks the result: `TestCorpusTextIsLiteralInSource`.
