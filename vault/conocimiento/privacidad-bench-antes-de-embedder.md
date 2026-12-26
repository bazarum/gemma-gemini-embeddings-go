---
name: privacidad-bench-antes-de-embedder
description: "Read before reordering runBench: the check that needs no model goes first, and the privacy warning comes before building any model."
metadata:
  tipo: pitfall
  marcas:
    - {id: 0345fc4c230b, tipo: mencion, loop: 0, fecha: 2026-12-26T13:44:33.882768Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "06"}
    - {id: 3832f973b16c, tipo: mencion, loop: 0, fecha: 2026-12-26T13:44:27.070847Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: stream-1/06}
  ultima_marca: 2026-12-26T13:44:33.882768Z
  ultimo_uso_loop: 0
---

# The order of `runBench`

1. Options (`parseBench`), then the data (`checkData`).
2. The privacy warning, and Gemini out of the list if it has no permission.
3. The models are built, which checks the key.
4. The output folder is created and the vectors are requested.

Building a model before step 2 would create a Gemini client without permission. Creating the folder before step 3 would leave an empty `results/` after a missing key. Related: [the consent rule](allow-cloud-consentimiento-previo.md).
