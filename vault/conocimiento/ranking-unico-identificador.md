---
name: ranking-unico-identificador
description: "Read before touching the ranking: search and bench share eval.Rank, ties keep the order of the collection, and the answer is found by identifier."
metadata:
  tipo: decision
  marcas:
    - {id: a2f82f2bb6e0, tipo: mencion, loop: 0, fecha: 2026-12-26T13:43:52.309162Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: stream-1/06}
  ultima_marca: 2026-12-26T13:43:52.309162Z
  ultimo_uso_loop: 0
---

# One ranking for `search` and `bench`

- `eval.Rank` sorts with `vector.Cosine` and `vector.TopK`. There is no other ranking of vectors.
- Ties keep the order of the collection.
- The answer is found by its identifier (`rankOf`), never by comparing vectors: two documents with the same vector would share a rank (C8).
- Rank 0 means the answer is not in the results. It only happens with BM25, which leaves out documents without a word in common.

Test: `TestChunksAndTies`.
