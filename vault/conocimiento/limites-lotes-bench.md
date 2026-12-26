---
name: limites-lotes-bench
description: "Read before implementing the batched embed calls of the bench phase: per-request text limits for Gemini (100) and Ollama (32), and what 132 texts mean for C1/C2."
metadata:
  lecturas: 1
  ultima_lectura: 2026-12-26T13:31:31.492838Z
  tipo: referencia
  marcas:
    - {id: 8a1b6d6f8ba6, tipo: mencion, loop: 0, fecha: 2026-12-26T12:44:35.334969Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "01"}
  ultima_marca: 2026-12-26T12:44:35.334969Z
  ultimo_uso_loop: 0
---

# Batch limits of the `bench` phase

One concern: how many texts each request may carry when the bench embeds the
collection and the questions. Source of truth: [spec 05](../../docs/specs/05-benchmark.md),
section "Requests" (368fc61, lines 43–44) and acceptance criterion C1 (line 90).

## Limits per model

- **Gemini:** at most **100 texts per request**. The API rejects more.
- **Ollama:** at most **32 texts per request**, with `options.num_ctx` at
  **8192** and `truncate: false` (the same rule as
  [ollama-client.md](ollama-client.md), which does not carry the limit itself).

## What 132 texts mean

The collection (72 texts) and the questions (60) together are **132** (counts
verified in [contar-numeros-b1-b5.md](contar-numeros-b1-b5.md)).

- C1 (line 90): a fake Gemini server that rejects more than 100 texts receives
  the 132 in **two requests**, and the vectors keep the order of the texts.
- C2: if the second batch fails, running again asks only for the texts that
  were missing — batches already received stay in the cache.
- A failed batch is reported by identifier, never by content.

## Related

- [pitfalls-genai-embedding-v1-85.md](pitfalls-genai-embedding-v1-85.md) — its
  «Not checked yet» question ("whether the API accepts all 132 texts in one
  request") is answered by the spec: no, the limit is 100; 132 needs two
  requests. The fake-server tests cannot confirm it against the real API.