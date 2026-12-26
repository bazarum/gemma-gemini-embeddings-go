---
name: modelos-index
description: EmbeddingGemma 2 through Ollama, Gemini Embedding 2 and the fake embedder.
---

# Models

EmbeddingGemma 2 through Ollama, Gemini Embedding 2 and the fake embedder.

**Source of truth:** [02-architecture.md](../../docs/specs/02-architecture.md)

## Focus

- One function builds the prefixes for both models.
- Gemini: each text goes in its own `Content`, or the API returns one aggregated vector.
- Every vector is checked: empty, zeros or NaN are errors.
- Tests use a fake or `httptest`, never the real models.

## Related

- [Architecture](../arquitectura/index.md)
- [Measurement](../medicion/index.md)

Back to the [vault index](../index.md).
