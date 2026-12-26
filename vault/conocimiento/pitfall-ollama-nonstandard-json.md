---
name: pitfall-ollama-nonstandard-json
description: "Read before changing how the Ollama response is decoded: broken vectors may arrive as NaN or Infinity without quotes, which encoding/json rejects."
metadata:
  lecturas: 6
  ultima_lectura: 2026-12-26T12:51:05.2538Z
  tipo: pitfall
  marcas:
    - {id: 336e364a6861, tipo: mencion, loop: 0, fecha: 2026-12-26T10:56:44.772699Z, objetivo: build-the-embeddings-search-example-buil, tarea: "09"}
    - {id: 9c6251c6df81, tipo: mencion, loop: 0, fecha: 2026-12-26T10:56:29.025801Z, objetivo: build-the-embeddings-search-example-buil, tarea: stream-1/09}
  ultima_marca: 2026-12-26T10:56:44.772699Z
  ultimo_uso_loop: 0
---

# NaN and Infinity are not valid JSON

A broken vector can arrive with `NaN`, `Infinity` or `-Infinity` without quotes. `encoding/json` rejects them, so the error would appear before our validation and would not name the text (A4).

`restoreNonStandardNumbers` puts those three literals in quotes, only outside strings, and `ollamaValue` turns them back into numbers. The vector then reaches the validation, and the error names the text.

The tests send a raw `[NaN]` from an `httptest` server. It has not been observed with a real model yet.

The Gemini library has the same limit: see [pitfalls-genai-embedding-v1-85.md](pitfalls-genai-embedding-v1-85.md).
