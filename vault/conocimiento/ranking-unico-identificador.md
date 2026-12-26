---
name: ranking-unico-identificador
description: "Read before touching ranking, ranks or search results in internal/eval or main.go: the single ranking rule of task 04 — vector.Cosine plus sort.SliceStable, answer position by document identifier, never by comparing vectors (C8) — plus the grouping of chunks by `doc` (spec 04, B3): one document, one rank, counted once in BM25 and in each model."
metadata:
  tipo: decision
  marcas:
    - {id: a2f82f2bb6e0, tipo: mencion, loop: 0, fecha: 2026-12-26T13:43:52.309162Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: stream-1/06}
  ultima_marca: 2026-12-26T13:43:52.309162Z
  ultimo_uso_loop: 0
---

# Ranking único, por identificador de documento

Decisión de la tarea 04 del objetivo `write-the-bench-code-finish-bench-as-des` (spec 05, `docs/specs/05-benchmark.md`, "Ranking" y criterio C8): `search` y `bench` comparten un único ranking en `internal/eval`, y no existe ningún otro.

## La regla

- La única similitud es `vector.Cosine` (`internal/eval/rank.go`, funciones `RankDocs` y `RankRankOfDoc`).
- El orden se fija con `sort.SliceStable` sobre las puntuaciones: los empates conservan el orden de la colección, así que dos documentos con vectores idénticos nunca comparten rank (C8).
- La posición de la respuesta se encuentra por identificador de documento (`RankRankOfDoc` busca el `answerID` entre los hits), nunca comparando vectores.
- Prohibido `reflect.DeepEqual` y cualquier comparación de vectores para asignar ranks.
- Los vectores con dirección indefinida se omiten del ranking; los embedders ya los rechazan.

## Agrupación por `doc` (spec 04, criterio B3)

Regla de la spec 04 (`docs/specs/04-local-collection.md`, líneas 23–24 y criterio B3): una línea de `corpus.jsonl` puede llevar `doc`, el identificador del documento completo; varios chunks comparten `doc` y `answer_id` apunta a él. Sin `doc`, el documento es la línea misma.

- Un documento repartido en chunks que comparten `doc` aparece **una sola vez** en el ranking, **en la posición de su mejor chunk**, y cuenta una sola vez en BM25 y en cada modelo.
- La fusión ocurre antes de medir: `evalDocs` de `main.go` agrupa los chunks bajo su `doc`, une sus textos (`"\n\n"`) y devuelve un `eval.Doc` por documento; todo el flujo de `bench` (BM25, gemma y gemini) trabaja sobre `evalDocs`, así que ningún modelo ve los chunks sueltos.
- El ranking base no cambia: sigue siendo `vector.Cosine` + `sort.SliceStable` sobre un documento ya fusionado.
- Prueba literal: `TestB3ChunkedDocumentCountedOnce` de `main_test.go` (commits 3570107 y a63e058): un documento de 3 chunks cuenta una sola vez en el informe (4 líneas → 2 documentos), el documento agrupado guarda los tres chunks, y con puntajes deterministas toma el rank de su mejor chunk una sola vez.

## Qué cambió

El ranking propio de `main.go` — `rank`, `bestRank`, `indexOfDoc`, `equalVectors` y `cosine` — se retiró (commit fcee3e4). `search` usa ahora `eval.RankDocs` y `bench` usa `eval.RankRankOfDoc` por `AnswerID`; tampoco queda ningún mapa `byID` ni búsqueda del answer por igualdad de vectores. Verificación: `grep -n "func cosine\|func rank\|func bestRank\|func indexOfDoc\|func equalVectors" main.go` no encuentra nada.

## Evidencia

- Spec 05 (`docs/specs/05-benchmark.md`, líneas 36–38): "Ranking always uses `vector.Cosine` [...] The rank is found by document identifier, never by comparing vectors. Ties keep the order of the collection."
- Producto commiteado: `internal/eval/rank.go` (commit fcee3e4), con `RankDocs` y `RankRankOfDoc` documentados contra C8.
- `main_test.go` cubre el caso: 4 documentos con vectores idénticos reciben ranks 1 y 2 separados.
- Spec 04 (`docs/specs/04-local-collection.md`, líneas 23–24 y B3): "A document takes the rank of its best chunk and counts only once. This applies to BM25 and to both models."
- Producto commiteado: la agrupación `evalDocs` de `main.go` y la prueba `TestB3ChunkedDocumentCountedOnce` de `main_test.go` (commits 3570107 y a63e058), sobre el ranking base `internal/eval/rank.go` (fcee3e4).

## Alta (hoja de construcción, tarea 04)

Nota creada en esta iteración de Ralph. El reparto pedido se consultó con `concilio vault leer runbooks/partir-notas-grandes.md spec/vault/convencion-tipo-de-documento.md --sin-registrar --json`: esos runbooks y specs no existen en este repositorio (error `vault document "runbooks/partir-notas-grandes.md" not found`), así que no hubo reparto que aplicar; el frontmatter sigue la convención de las notas existentes de `vault/conocimiento/` (tipo en `metadata.tipo`, `name` en kebab-case, `description` de una línea que dice cuándo consultar la nota), validada por `concilio vault jerarquia` tras el commit. La primera marca de Ralph queda escrita por el loop al cerrar esta hoja.