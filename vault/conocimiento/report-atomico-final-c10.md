---
name: report-atomico-final-c10
description: Read before touching how bench writes its outputs — results.json and summary.md are written only at the end and only if everything went well, through tempfile + rename (atomic write); a run that fails halfway never reaches the write and leaves earlier results untouched (C10).
metadata:
  tipo: decision
  marcas:
    - {id: 182c34f41f40, tipo: mencion, loop: 0, fecha: 2026-12-26T14:01:46.843507Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "09"}
  ultima_marca: 2026-12-26T14:01:46.843507Z
  ultimo_uso_loop: 0
---

# Escritura final atómica del reporte del bench (C10)

Decisión de la tarea 09 del objetivo `write-the-bench-code-finish-bench-as-des` (spec 05, `docs/specs/05-benchmark.md`, línea 66 —«Both files are written at the end, and only if everything went well. A failed run does not change earlier results.»— y criterio C10 en la línea 99): cómo y cuándo escribe el bench sus ficheros de resultados.

## La regla

- **`results.json` y `summary.md` se escriben al final y solo si todo salió bien**: el reporte completo se conoce antes de tocar disco. Ningún error de búsqueda, de modelo o de latencia alcanza la escritura, así que un run que falla a mitad deja los resultados anteriores intactos. Spec 05: «A failed run does not change earlier results.»
- **Atomicidad con tempfile + rename**: `writeFileAtomic` (`internal/eval/report.go`) escribe cada fichero a un temporal (`os.CreateTemp(dir, name+".tmp-*")`) y lo renombra sobre el final (`os.Rename`); un fichero a medio escribir nunca reemplaza a uno completo. Si el rename o la escritura fallan, el temporal se elimina.
- **Un solo punto de escritura**: `writeBenchReport` (`main.go`) llama a `eval.WriteReport` una única vez, después de todas las búsquedas, comparaciones, crossover y latencia; el comentario en `main.go` documenta que «a failed run never reaches here».
- **C10 pinneado por test**: `TestBenchFailedRunKeepsEarlierResultsC10` existe en dos capas —`internal/eval/bench_test.go` (a nivel de `WriteReport`) y `main_test.go` (a nivel de `bench`): con un run que falla a mitad, los ficheros anteriores del directorio de salida quedan exactamente como estaban.
- Consecuencia para `-models fake` sin `-out`: no hay directorio de salida, es error y no se escribe nada (C9, misma lógica de «no tocar resultados»).

## Evidencia

- Spec 05 (`docs/specs/05-benchmark.md`): línea 66, «Both files are written at the end, and only if everything went well. A failed run does not change earlier results.»; línea 99, criterio C10, «If a model fails halfway, earlier results stay as they were.»
- Producto commiteado (commit fc86093): `internal/eval/report.go` — `writeTempFile` + `writeFileAtomic` (tempfile + rename), `WriteReport` (documento completo de una sola vez, «a failed run never reaches this function»); `main.go` — `writeBenchReport` (única llamada al final de `runBench`) y el comentario de la ruta atómica en el cuerpo de `runBench`.
- Pins: `TestBenchFailedRunKeepsEarlierResultsC10` en `internal/eval/bench_test.go` y en `main_test.go`.

## Alta (hoja de construcción, tarea 09)

Nota creada en esta iteración de Ralph. El reparto pedido se consulta igual que en la hoja hermana (`un-vector-completo-tamanos-derivados`, tarea 04): los runbooks y specs de reparto citados (`runbooks/partir-notas-grandes.md`, `spec/vault/convencion-tipo-de-documento.md`) no existen en este repositorio, así que no hubo reparto que aplicar; el frontmatter sigue la convención de las notas existentes de `vault/conocimiento/` (tipo `decision` en `metadata.tipo`, `name` en kebab-case, `description` de una línea que dice cuándo consultar la nota). La primera marca de Ralph la escribe el loop al cerrar la hoja con `concilio vault marcar`.