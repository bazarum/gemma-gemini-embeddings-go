---
name: embed-cache-key
description: Read before changing the cache in internal/eval/cache.go or judging a cache change: the required cache key from spec 05 (model + requested dimensions + exact prefixed text) and the id-only key the code uses today.
metadata:
  tipo: decision
---

# Embedding cache key: what it must hash

Source of truth: [spec 05](../../docs/specs/05-benchmark.md), "Cache" and criterion C3.

## The decision

The cache key must be a SHA-256 of three things:

1. the model,
2. the number of dimensions requested,
3. the exact text sent, prefix included (the result of `TextString`).

Each cache entry stores only the full vector. A change to the model, the requested dimensions, or one character of a text, its title or its prefix, must miss the cache and ask for the vector again (C3); changing nothing must ask for none.

## What the code does today (2026 review of task 05)

`internal/eval/cache.go` does not follow that rule:

- `cachePath` (line 34) and `readCache` (line 120) compute the key as `sha256.Sum256([]byte(t.ID))`: only the identifier, not the text and not the requested dimensions.
- The hit path deliberately ignores the dimension: line 79 ("any file of this model/kind/id with any dimension") and line 133 ("a hit works for any dimension of the same model/kind/id") match on the id hash alone.

Consequence: changing a text without changing its id returns the old vector, which fails C3.

## Pending work

Applying the corrected key is a code change, not a decision to revisit: it belongs to the first task of spec 05 that touches the cache ("Vectors. Gemini at 3,072, batches in both clients, tokens and the new cache key."). The review of task 05 deliberately did not change the product.

Related: [embed-contract-and-prefixes.md](embed-contract-and-prefixes.md) (the prefixes that must be inside the hashed text).