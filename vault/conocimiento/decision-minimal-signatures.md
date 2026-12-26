---
name: decision-minimal-signatures
description: "Read when the spec names a function or a type without giving its signature: declare the smallest one its use needs and write down why."
metadata:
  tipo: decision
  marcas:
    - {id: 3a3e2282b325, tipo: mencion, loop: 0, fecha: 2026-12-26T10:25:50.482501Z, objetivo: build-the-embeddings-search-example-buil, tarea: "03"}
    - {id: a5132e367e8b, tipo: mencion, loop: 0, fecha: 2026-12-26T10:30:46.6055Z, objetivo: build-the-embeddings-search-example-buil, tarea: "04"}
  ultima_marca: 2026-12-26T10:30:46.6055Z
  ultimo_uso_loop: 0
---

# Minimal signatures when the spec only names a symbol

When a spec names a symbol without its signature, declare the smallest one that the described use needs, and note the choice in the task. Do not add options, settings or extra errors.

This is about structure only. Literal text, such as prefixes, is copied exactly: see [pitfalls-literals-single-source.md](pitfalls-literals-single-source.md). If the doubt affects visible behavior, it is a question for the author and not a decision.

## Signatures chosen this way

- `internal/vector`: `Normalize`, `Truncate`, `Cosine` and `TopK`. `Cosine` later gained an error, because spec 01 (A3) asks for one when sizes differ.
- `internal/bm25`: `Search(query string, corpus []string, k int) []int`.
- `internal/eval`: `Hit(rank, k int) bool`, `MRR(rank, topK int) float64` and `Report`, with 1-based ranks and hit counts.
- `internal/embed`: `NewOllama() *Ollama` and `TextString(Text) string`. The signature of `Embed` was not a choice: the `Embedder` contract in spec 02 fixes it.
