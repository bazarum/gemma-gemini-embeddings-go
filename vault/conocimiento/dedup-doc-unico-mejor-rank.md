---
name: dedup-doc-unico-mejor-rank
description: "Read before touching how chunks are ranked in internal/eval: a document takes the rank of its best chunk and counts once (B3, spec 04)."
metadata:
  tipo: decision
---

# A document in chunks takes the rank of its best chunk

- Every chunk gets its own vector and its own place in the ranking. `rankOf` then walks the ranking and counts each document once, at its first chunk.
- It is the same function for BM25, both models and the crossover.
- Do not join the chunks into one text before ranking: it can exceed the limit of the model, and the best chunk is lost. Do not keep only the first chunk either: the answer may be in another one.

Tests: `TestChunksAndTies` and `TestBestChunkCounts`. Rule: [spec 04](../../docs/specs/04-local-collection.md), "Long texts".
