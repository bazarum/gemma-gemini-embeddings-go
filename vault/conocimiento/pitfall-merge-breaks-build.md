---
name: pitfall-merge-breaks-build
description: "Read after merging branches: a merge without conflicts can still leave code that does not compile when one side renamed a symbol."
metadata:
  lecturas: 4
  ultima_lectura: 2026-12-26T13:04:10.252787Z
  tipo: pitfall
  marcas:
    - {id: e2e8114cdebe, tipo: mencion, loop: 0, fecha: 2026-12-26T10:58:54.446066Z, objetivo: build-the-embeddings-search-example-buil, tarea: "11"}
  ultima_marca: 2026-12-26T10:58:54.446066Z
  ultimo_uso_loop: 0
---

# A clean merge can break the build

One branch renamed `prefix` to `TextString` and the other still called `prefix`. Git found no conflict, because they had touched different files, but merge `3907508` did not compile. `6585b68` fixed it, including comments and tests that used the old name.

After every merge, run all three before anything else:

```bash
go build ./...
go vet ./...
go test ./...
```

If something is red, fix that first. Do not build on top of it.
