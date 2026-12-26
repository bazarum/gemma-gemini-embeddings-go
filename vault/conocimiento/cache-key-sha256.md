---
name: cache-key-sha256
description: "Read before touching the vector cache in internal/eval/cache.go: what the key covers, where the files are and when a file counts as missing."
metadata:
  tipo: referencia
  marcas:
    - {id: 2cc046813d96, tipo: mencion, loop: 0, fecha: 2026-12-26T13:26:45.409Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "04"}
    - {id: e568202e356a, tipo: mencion, loop: 0, fecha: 2026-12-26T14:06:49.168502Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "10"}
  ultima_marca: 2026-12-26T14:06:49.168502Z
  ultimo_uso_loop: 0
---

# The key of the vector cache

- The key is a SHA-256 of the model, the dimensions requested and the exact text sent, prefix included (`cachePath`). No identifier or text appears in the file name.
- The folder is `.cache/` for `testdata/` and `<out>/.cache/` for another collection.
- A file with the wrong size counts as missing and is requested again.
- Each batch is saved as it arrives, through `embed.BatchEmbedder`. Saving after the last batch would lose the earlier ones when a later one fails (C2).

Test: `TestCache`. Rule: [spec 05](../../docs/specs/05-benchmark.md), "Cache".
