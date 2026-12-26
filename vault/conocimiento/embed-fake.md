---
name: embed-fake
description: "Read when a test needs an embedder without a network, or before changing Fake: what it does and what its tests guarantee."
metadata:
  lecturas: 6
  ultima_lectura: 2026-12-26T13:06:49.385155Z
  tipo: interfaz
  marcas:
    - {id: 4c3878fb9e18, tipo: mencion, loop: 0, fecha: 2026-12-26T13:44:06.649434Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: stream-1/06}
    - {id: 709a981c9162, tipo: mencion, loop: 0, fecha: 2026-12-26T10:47:07.79958Z, objetivo: build-the-embeddings-search-example-buil, tarea: stream-1/10}
    - {id: b3888c20d010, tipo: mencion, loop: 0, fecha: 2026-12-26T10:47:18.285826Z, objetivo: build-the-embeddings-search-example-buil, tarea: "10"}
  ultima_marca: 2026-12-26T13:44:06.649434Z
  ultimo_uso_loop: 0
---

# Fake: the embedder for tests

`Fake`, in `internal/embed/fake.go`, implements the contract in [embed-contract-and-prefixes.md](embed-contract-and-prefixes.md) with no network, no Ollama, no credentials and no randomness.

- Each vector comes from a SHA-256 of the text body, with 32 dimensions (`fakeDim`) and norm 1.
- It knows nothing about meaning. The hits that `bench` reports with it are noise and only show that the program runs.

`fake_test.go` guarantees that:

- N texts give N vectors, in the same order;
- the same input always gives the same vectors;
- no texts give no vectors and no error;
- the dimension is constant, and there are no zeros and no NaN.

## Consequence for grouped documents (spec 04, criterion B3)

Because the vector is a hash of the text body alone, the body of a grouped document (the chunks sharing a `doc`, joined by `evalDocs` in `main.go`) is a different string from any single chunk's body, so its vector can never equal the vector of one of its chunks. There is no "combine chunk vectors" shortcut with `Fake`: each text embeds independently, from its own body (`fakeVector` in `internal/embed/fake.go`, commit b512110).

That is why `TestB3ChunkedDocumentCountedOnce` in `main_test.go` (commit 3570107) splits the B3 check in two:

- "appears only once" is verified through the report and `evalDocs` directly: four corpus lines count as two documents, and the grouped document holds every chunk's text;
- "takes the rank of its best chunk" with scores that guarantee the order is verified with hand-made scores an embedder cannot produce (e.g. `-1` against a query), plus `RankRankOfDoc` over the fake's real vectors, which checks the rule without needing the fake's hash to order anything.
