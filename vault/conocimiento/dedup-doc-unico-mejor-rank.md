---
name: dedup-doc-unico-mejor-rank
description: Read before touching document loading, ranking inputs or the report in bench (main.go, internal/eval): lines sharing "doc" collapse into one document that takes the rank of its best chunk and counts once in BM25 and both models (B3, spec 04).
metadata:
  tipo: decision
---

# Deduplicación por `doc`: un documento, un conteo en su mejor rank

Decisión de la tarea 10 del objetivo `write-the-bench-code-finish-bench-as-des` (spec 04, `docs/specs/04-local-collection.md`, "Long texts", criterio B3): un documento con varias líneas que comparten `doc` se colapsa antes del ranking y cuenta una sola vez en BM25 y en los dos modelos; ocupa el rank de su mejor chunk. Sin `doc`, el documento es la línea misma.

## La regla

- Una línea de `corpus.jsonl` puede llevar `doc`, el identificador del documento completo al que apunta `answer_id`. Varias líneas (chunks) comparten `doc`.
- `eval.Dedup` (`internal/eval/bench.go`) colapsa los chunks en documentos completos: cada `Doc` distinto conserva el ID, título y texto de su primera línea; los demás chunks del mismo `Doc` se descartan. Devuelve además el índice del mejor (más pequeño) chunk de cada `Doc` (`ChunkBestRank`), para que las búsquedas den al documento el rank de su mejor chunk.
- Sin `doc`, la clave es el propio ID de la línea: el documento es la línea.
- El programa no trocea textos: recibe los chunks hechos (spec 04). No hay que añadir troceado propio.
- La deduplicación ocurre después de cargar el corpus y antes de que cualquier searcher (`bm25Searcher`, embedders, crossover) vea los documentos: `runBench` en `main.go` llama a `dedupDocs` tras `loadCorpus`. Los tres searchers ven una sola entrada por documento.
- Los grupos siguen leyéndose de las queries de `-data`; no cambian con la deduplicación.

## Evidencia

- Spec 04, criterio B3: "A document with three chunks appears only once, at the rank of the best one."
- `internal/eval/bench.go`: `Doc.DocID` y `Dedup` (commit b4e48f0).
- `main.go`: `dedupDocs`, llamado desde `runBench` tras cargar el corpus (mismo commit).
- `TestBenchDedupDocCountsOnceAtBestRankB3` en `internal/eval/bench_test.go`: la forma del dedup, BM25 y ambos embedders fake.
- `TestBenchDedupDocCountsOnceB3` en `main_test.go`: a nivel de programa, tres chunks comparten `doc`, el informe reporta 2 documentos y el grupo "mine" leído de los datos.

## Alta (hoja de construcción, tarea 10)

Nota creada en esta iteración de Ralph, mediante el alta de Ralph para el par `write-the-bench-code-finish-bench-as-des` / tarea 10 (stream-1/10.md). El reparto pedido se consultó con `concilio vault leer runbooks/partir-notas-grandes.md spec/vault/convencion-tipo-de-documento.md --sin-registrar --json`: esos runbooks y specs no existen en este repositorio (error `vault document "runbooks/partir-notas-grandes.md" not found`, exit 2), así que no hubo reparto que aplicar; el frontmatter sigue la convención de las notas vigentes de `vault/conocimiento/` (tipo en `metadata.tipo`, `name` en kebab-case, `description` de una línea que dice cuándo consultar la nota), igual que `ranking-unico-identificador.md`, creada con el mismo bloqueo de runbooks en la tarea 04. La primera marca de Ralph queda escrita por el loop al cerrar esta hoja.