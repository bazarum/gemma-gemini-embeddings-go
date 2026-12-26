---
name: pitfalls-literals-single-source
description: "Read before copying a prefix, a collection text or a question into code or documents: copy it exactly from its single source and check it with a test."
metadata:
  lecturas: 12
  ultima_lectura: 2026-12-26T12:39:45.224117Z
  tipo: pitfall
  marcas:
    - {id: 36dd80c31a1d, tipo: mencion, loop: 0, fecha: 2026-12-26T10:14:50.22348Z, objetivo: "02. Prefixes exactly as in spec 02", tarea: stream-1/02}
    - {id: 507a915a3743, tipo: mencion, loop: 0, fecha: 2026-12-26T10:15:05.606693Z, objetivo: build-the-embeddings-search-example-buil, tarea: "02"}
    - {id: e648cdece2d9, tipo: mencion, loop: 0, fecha: 2026-12-26T10:43:38.114911Z, objetivo: build-the-embeddings-search-example-buil, tarea: stream-1/08}
  ultima_marca: 2026-12-26T10:43:38.114911Z
  ultimo_uso_loop: 0
---

# Literals: copy exactly, from one place

An almost identical prefix looks right and changes what the model receives. It happened while writing the tasks: a document without a title appeared as `text: {content}` instead of `title: none | text: {content}`.

1. Copy literals exactly: no renaming, translating or trimming.
2. Each literal has one home. Prefixes live in `internal/embed/prefix.go`, following spec 02. Collection texts live in `testdata/sources/`.
3. If the spec leaves a doubt, ask. Do not reinterpret it.
4. Check with a test: `TestCorpusTextIsLiteralInSource` for the collection and the prefix table test for A5.

The table is in [embed-contract-and-prefixes.md](embed-contract-and-prefixes.md).
