---
name: ollama-client
description: "Read before changing the Ollama client in internal/embed: how the /api/embed request is built and which vectors are rejected."
metadata:
  lecturas: 2
  ultima_lectura: 2026-12-26T13:03:20.618406Z
  tipo: referencia
  marcas:
    - {id: 8493071a64ea, tipo: mencion, loop: 0, fecha: 2026-12-26T12:56:16.006102Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: stream-1/03}
    - {id: 98a2dac54b7c, tipo: mencion, loop: 0, fecha: 2026-12-26T13:03:25.236809Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: stream-1/05}
    - {id: 9dff920357ea, tipo: mencion, loop: 0, fecha: 2026-12-26T10:30:23.201618Z, objetivo: build-the-embeddings-search-example-buil, tarea: "04"}
  ultima_marca: 2026-12-26T13:03:25.236809Z
  ultimo_uso_loop: 0
---

# Ollama client for EmbeddingGemma 2

The contract and the prefixes are in [embed-contract-and-prefixes.md](embed-contract-and-prefixes.md). Source of truth: [spec 02](../../docs/specs/02-architecture.md), "EmbeddingGemma 2 with Ollama".

## Request

- `POST /api/embed` with `net/http`, no external dependencies.
- `http://localhost:11434` by default; `OLLAMA_HOST` changes it.
- The full model tag, `embeddinggemma-2:270m-q8_0-text`, so results can be repeated.
- `"truncate": false` in every request: a text that is too long must fail, not be cut silently.

Since commit b512110 (plan task `stream-1/03`) the client no longer sends one request per call: `Embed` splits the texts into batches of at most 32 (`ollamaBatchLimit = 32`, `internal/embed/ollama.go`) and POSTs each batch separately. Every batch request carries `truncate: false` and `options.num_ctx` 8192 (`ollamaNumCtx`, request built in `internal/embed/ollama.go`). A failed batch raises an error with the 1-based batch number and the IDs of its texts, never their content (`batchErr`, `internal/embed/batch.go`): `embed: batch N (texts <ids>): <cause>`. Per-batch `truncate: false` does not weaken the rule above: each text still fails instead of being cut. The Validation rules below are unchanged and apply to every batch.

## Long texts need `num_batch`

`num_ctx` is not enough for a text of more than 2,048 tokens: Ollama 0.40.25 answers 413, "the input length exceeds the context length", because its physical batch stays at 2,048. The client sends `num_batch` with the same value as `num_ctx`. The vectors of short texts do not change.

## Validation

In float16, EmbeddingGemma 2 can return NaN or degraded vectors **without an error**. The client therefore rejects, naming the text ID:

- an empty vector, one with only zeros, or one with any NaN;
- a number of vectors different from the number of texts;
- any HTTP status other than 200, or an `error` field in the response. The message from Ollama is kept, because it says when the model has not been pulled.
