---
name: ollama-client
description: "Read before changing the Ollama client in internal/embed: how the /api/embed request is built and which vectors are rejected."
metadata:
  tipo: referencia
  marcas:
    - {id: 9dff920357ea, tipo: mencion, loop: 0, fecha: 2026-12-26T10:30:23.201618Z, objetivo: build-the-embeddings-search-example-buil, tarea: "04"}
  ultima_marca: 2026-12-26T10:30:23.201618Z
  ultimo_uso_loop: 0
---

# Ollama client for EmbeddingGemma 2

The contract and the prefixes are in [embed-contract-and-prefixes.md](embed-contract-and-prefixes.md). Source of truth: [spec 02](../../docs/specs/02-architecture.md), "EmbeddingGemma 2 with Ollama".

## Request

- `POST /api/embed` with `net/http`, no external dependencies.
- `http://localhost:11434` by default; `OLLAMA_HOST` changes it.
- The full model tag, `embeddinggemma-2:270m-q8_0-text`, so results can be repeated.
- `"truncate": false` always: a text that is too long must fail, not be cut silently.

## Validation

In float16, EmbeddingGemma 2 can return NaN or degraded vectors **without an error**. The client therefore rejects, naming the text ID:

- an empty vector, one with only zeros, or one with any NaN;
- a number of vectors different from the number of texts;
- any HTTP status other than 200, or an `error` field in the response. The message from Ollama is kept, because it says when the model has not been pulled.
