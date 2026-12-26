---
name: ranking-unico-identificador
description: Read before touching ranking, ranks or search results in internal/eval or main.go: the single ranking rule of task 04 — vector.Cosine plus sort.SliceStable, answer position by document identifier, never by comparing vectors (C8).
metadata:
  tipo: decision
---

# Ranking único, por identificador de documento

Decisión de la tarea 04 del objetivo `write-the-bench-code-finish-bench-as-des` (spec 05, `docs/specs/05-benchmark.md`, "Ranking" y criterio C8): `search` y `bench` comparten un único ranking en `internal/eval`, y no existe ningún otro.

## La regla

- La única similitud es `vector.Cosine` (`internal/eval/rank.go`, funciones `RankDocs` y `RankRankOfDoc`).
- El orden se fija con `sort.SliceStable` sobre las puntuaciones: los empates conservan el orden de la colección, así que dos documentos con vectores idénticos nunca comparten rank (C8).
- La posición de la respuesta se encuentra por identificador de documento (`RankRankOfDoc` busca el `answerID` entre los hits), nunca comparando vectores.
- Prohibido `reflect.DeepEqual` y cualquier comparación de vectores para asignar ranks.
- Los vectores con dirección indefinida se omiten del ranking; los embedders ya los rechazan.

## Qué cambió

El ranking propio de `main.go` — `rank`, `bestRank`, `indexOfDoc`, `equalVectors` y `cosine` — se retiró (commit fcee3e4). `search` usa ahora `eval.RankDocs` y `bench` usa `eval.RankRankOfDoc` por `AnswerID`; tampoco queda ningún mapa `byID` ni búsqueda del answer por igualdad de vectores. Verificación: `grep -n "func cosine\|func rank\|func bestRank\|func indexOfDoc\|func equalVectors" main.go` no encuentra nada.

## Evidencia

- Spec 05 (`docs/specs/05-benchmark.md`, líneas 36–38): "Ranking always uses `vector.Cosine` [...] The rank is found by document identifier, never by comparing vectors. Ties keep the order of the collection."
- Producto commiteado: `internal/eval/rank.go` (commit fcee3e4), con `RankDocs` y `RankRankOfDoc` documentados contra C8.
- `main_test.go` cubre el caso: 4 documentos con vectores idénticos reciben ranks 1 y 2 separados.

## Alta (hoja de construcción, tarea 04)

Nota creada en esta iteración de Ralph. El reparto pedido se consultó con `concilio vault leer runbooks/partir-notas-grandes.md spec/vault/convencion-tipo-de-documento.md --sin-registrar --json`: esos runbooks y specs no existen en este repositorio (error `vault document "runbooks/partir-notas-grandes.md" not found`), así que no hubo reparto que aplicar; el frontmatter sigue la convención de las notas existentes de `vault/conocimiento/` (tipo en `metadata.tipo`, `name` en kebab-case, `description` de una línea que dice cuándo consultar la nota), validada por `concilio vault jerarquia` tras el commit. La primera marca de Ralph queda escrita por el loop al cerrar esta hoja.