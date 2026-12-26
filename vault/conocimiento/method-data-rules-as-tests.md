---
name: method-data-rules-as-tests
description: "Read when checking properties of data (limits, counts, literal text, unique ids): write them as tests that read the real file."
metadata:
  lecturas: 4
  ultima_lectura: 2026-12-26T13:31:25.467258Z
  tipo: pitfall
  marcas:
    - {id: 7eb6f091629a, tipo: mencion, loop: 0, fecha: 2026-12-26T10:50:34.87763Z, objetivo: build-the-embeddings-search-example-buil, tarea: "07"}
    - {id: 9e646aab0314, tipo: mencion, loop: 0, fecha: 2026-12-26T10:44:18.253567Z, objetivo: build-the-embeddings-search-example-buil, tarea: "06"}
  ultima_marca: 2026-12-26T10:50:34.87763Z
  ultimo_uso_loop: 0
---

# Data rules live in tests

A rule checked once by hand is lost with the next change. A test fails on its own.

1. Limits, counts per group, literal text and unique ids are tests that read the real file: `internal/corpus` and `internal/queries`.
2. The tests live in a package. `go test ./...` skips `testdata/`.
3. When items can share an answer, each has its own `id`, and `answer_id` points to the text. The test checks that the text exists and belongs to the right group.
4. Do not prove that something is absent with `grep` over a whole file: it also matches the comments that explain the rule.

Tests cannot tell whether a question has a single right answer. The author checks that.

Related: [decision-recheck-numbers-before-fixing.md](decision-recheck-numbers-before-fixing.md).
