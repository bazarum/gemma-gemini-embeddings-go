---
name: text-prefixes
description: "Read before touching the prefixes: why both models share one function and where the format comes from."
metadata:
  lecturas: 4
  ultima_lectura: 2026-12-26T12:58:30.044864Z
  tipo: decision
  marcas:
    - {id: d89b32443828, tipo: mencion, loop: 0, fecha: 2026-12-26T10:11:27.858847Z, objetivo: build-the-embeddings-search-example-buil, tarea: "01"}
  ultima_marca: 2026-12-26T10:11:27.858847Z
  ultimo_uso_loop: 0
---

# Why there is a single prefix function

Both models recommend the same format, so `internal/embed` has one function for both and nothing else copies the literals. Spec 02 lists the two sources: the [EmbeddingGemma 2 model card](https://ai.google.dev/gemma/docs/embeddinggemma/model_card_2) and the [Gemini embeddings guide](https://ai.google.dev/gemini-api/docs/embeddings).

The table and the examples are in [embed-contract-and-prefixes.md](embed-contract-and-prefixes.md).
