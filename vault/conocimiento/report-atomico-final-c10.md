---
name: report-atomico-final-c10
description: "Read before touching when bench writes its report: only at the end, one rename per file, so a failed run keeps the earlier results (C10)."
metadata:
  tipo: decision
  marcas:
    - {id: 182c34f41f40, tipo: mencion, loop: 0, fecha: 2026-12-26T14:01:46.843507Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "09"}
  ultima_marca: 2026-12-26T14:01:46.843507Z
  ultimo_uso_loop: 0
---

# The report is written at the end

- `Report.Write` is the last step of `runBench`. A model that fails halfway never reaches it.
- `writeFile` writes a temporary file and renames it. The cache uses the same function.

Test: `TestBenchFailure`. Rule: [spec 05](../../docs/specs/05-benchmark.md), "Metrics and report".
