---
name: un-vector-completo-tamanos-derivados
description: "Read before adding a size or a search to bench: each model is asked once at full size and everything else is computed from those vectors (C4, C5)."
metadata:
  lecturas: 1
  ultima_lectura: 2026-12-26T13:46:56.867395Z
  tipo: referencia
  marcas:
    - {id: 4c05339b0966, tipo: mencion, loop: 0, fecha: 2026-12-26T13:27:06.159252Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "04"}
  ultima_marca: 2026-12-26T13:27:06.159252Z
  ultimo_uso_loop: 0
---

# One full vector per text

- Gemini is asked at 3,072 dimensions and Gemma at 768. `eval.Run` cuts the smaller sizes in memory with `vector.Truncate`, which normalizes again.
- The crossover reuses the same vectors: documents of one model and questions of the other, both at 768.
- Only the full vector is stored.
- `checkDimensions` asks Gemini for one document at 768 and compares it with the local cut. Under 0.999 the report shows a warning. In the measurement of 26 December 2026 the cosine was 1.000000.
