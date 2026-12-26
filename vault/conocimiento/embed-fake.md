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

## Consequence for the tests

The vectors of `Fake` have no meaning, so no test can expect a rank from them. Tests that need a known order use `axisModel` in `internal/eval/bench_test.go`: each text gets a 1 in one position, and the ranks are worked out by hand.
