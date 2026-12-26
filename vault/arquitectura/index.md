---
name: arquitectura-index
description: Packages, contracts, dependencies and the terminal program.
---

# Architecture

Packages, contracts, dependencies and the terminal program.

**Source of truth:** [02-architecture.md](../../docs/specs/02-architecture.md)

## Focus

- `internal/vector` and `internal/bm25` are pure and have no dependencies.
- Vectors of different sizes are an error, never a result.
- `main.go` only has `search` and `bench`.
- Direct dependencies: the standard library and `google.golang.org/genai`.

## Related

- [Models](../modelos/index.md)
- [Measurement](../medicion/index.md)

Back to the [vault index](../index.md).
