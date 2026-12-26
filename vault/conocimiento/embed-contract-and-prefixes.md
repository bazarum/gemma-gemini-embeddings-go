---
name: embed-contract-and-prefixes
description: "Read before changing internal/embed or its tests: the fixed contract (Kind, Text, Embedder) and the prefix table with the exact literals from spec 02."
metadata:
  lecturas: 29
  ultima_lectura: 2026-12-26T13:26:07.033309Z
  tipo: interfaz
  marcas:
    - {id: 5a5115934f6f, tipo: mencion, loop: 0, fecha: 2026-12-26T10:46:36.17981Z, objetivo: build-the-embeddings-search-example-buil, tarea: stream-1/10}
    - {id: 925b16c142ed, tipo: mencion, loop: 0, fecha: 2026-12-26T13:13:39.832397Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: stream-1/08}
  ultima_marca: 2026-12-26T13:13:39.832397Z
  ultimo_uso_loop: 0
---

# internal/embed: contract and prefixes

Source of truth: [spec 02](../../docs/specs/02-architecture.md), "Contract" and "Prefixes".

```go
type Kind int // Query, CodeQuery, Document

type Text struct {
	ID, Title, Body string
	Kind            Kind
}

type Embedder interface {
	Name() string
	Embed(ctx context.Context, texts []Text) ([][]float32, error)
}
```

One vector per text, in the same order and not truncated. A different number of vectors is an error.

Both models recommend the same format, so a single function, `TextString`, builds it:

| `Kind` | Text sent |
|---|---|
| `Query` | `task: search result \| query: {content}` |
| `CodeQuery` | `task: code retrieval \| query: {content}` |
| `Document` | `title: {title} \| text: {content}`, with `none` if there is no title |

A document without a title is sent as `title: none | text: {content}`, never as a bare `text: {content}`.

The callers choose the `Kind`: questions in the `code` group carry `"kind": "code_query"` in `testdata/queries.jsonl`, and `bench` must respect it.

The test embedder is described in [embed-fake.md](embed-fake.md).
