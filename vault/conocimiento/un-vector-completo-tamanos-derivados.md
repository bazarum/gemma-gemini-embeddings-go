---
name: un-vector-completo-tamanos-derivados
description: Read before touching the embed cache writes or vector sizes in internal/eval — only the full vector is stored (Gemini 3,072, Gemma 768); smaller sizes are derived with vector.Truncate re-normalized to norm 1 (C4), never written to disk, and the report sizes are float32 bytes via VectorBytes.
metadata:
  lecturas: 1
  ultima_lectura: 2026-12-26T13:46:56.867395Z
  tipo: referencia
  marcas:
    - {id: 4c05339b0966, tipo: mencion, loop: 0, fecha: 2026-12-26T13:27:06.159252Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "04"}
  ultima_marca: 2026-12-26T13:27:06.159252Z
  ultimo_uso_loop: 0
---

# Un vector completo en caché; los tamaños menores se derivan

Referencia de la tarea 04 del objetivo `write-the-bench-code-finish-bench-as-des` (spec 05, `docs/specs/05-benchmark.md`, línea 53 —sección "Cache"— y criterio C4 en la línea 93): qué se guarda en la caché de vectores y cómo se obtienen los tamaños menores que se miden.

## La regla

- **Solo se guarda el vector completo**: Gemini Embedding 2 a 3.072 dimensiones y EmbeddingGemma 2 a 768 (`gemmaFullDims = 768`, `geminiFullDims = 3072` en `internal/eval/bench.go`). Spec 05: "Only the full vector is stored. Smaller sizes are computed from it."
- Los tamaños menores medidos —Gemma 512/256/128 y Gemini 1536/768/256/128 (tabla `sizes` en `internal/eval/bench.go`)— se derivan **en memoria** con `vector.Truncate` desde el único vector en caché: corta al prefijo de n valores y lo re-normaliza a longitud 1 (`truncateAll` → `vector.Truncate` → `Normalize`). **Nunca se escriben en disco**: solo existe un fichero `.vec` por vector completo.
- Criterio C4: el vector truncado tiene norma 1. `TestEmbeddingTruncatesFromSingleFullVector` en `internal/eval/bench_test.go` verifica, para Gemini 1536/768/256/128, que la norma² es 1 (±1e-6) y que cada dimensión es el prefijo re-escalado, no el valor crudo.
- Los tamaños que informa el informe son **bytes float32** con `VectorBytes` (`dim * 4`, en `internal/eval/eval.go`): 768 → 3.072 bytes y 3.072 → 12.288 bytes. `SizeBytes` en `internal/eval/bench.go` lo expone por buscador (`VectorBytes(sizes[m.e.Name()][0])`: el tamaño siempre es el del vector completo, no el del tamaño truncado medido).
- La clave de caché incluye la dimensión pedida, pero como solo se pide el vector completo, la clave real siempre lleva 3.072 (Gemini) o 768 (Gemma); ver `cache-key-sha256.md`.

## Evidencia

- Spec 05 (`docs/specs/05-benchmark.md`): línea 53, "Only the full vector is stored. Smaller sizes are computed from it."; línea 93, criterio C4, "`GeminiEmbedder` returns 3,072 dimensions, and a truncated vector has norm 1."
- Producto commiteado: `internal/eval/bench.go` (commit d0b8614) — `NewEmbedding` ("The embedder is asked for the full vector once per text; smaller sizes are computed locally with vector.Truncate from the single full vector in the cache"), `truncateAll` (re-normaliza a longitud 1, C4), `SizeBytes` vía `VectorBytes`.
- `TestEmbeddingTruncatesFromSingleFullVector` en `internal/eval/bench_test.go`: un solo `CachedEmbed` del vector completo y las cuatro derivationes de Gemini con norma 1 (±1e-6) y prefijo re-escalado.

## Alta (hoja de construcción, tarea 04)

Nota creada en esta iteración de Ralph. El reparto pedido se consulta igual que en las hojas hermanas (`ranking-unico-identificador`, `cache-key-sha256`): los runbooks y specs de reparto citados (`runbooks/partir-notas-grandes.md`, `spec/vault/convencion-tipo-de-documento.md`) no existen en este repositorio, así que no hubo reparto que aplicar; el frontmatter sigue la convención de las notas existentes de `vault/conocimiento/` (tipo en `metadata.tipo`, `name` en kebab-case, `description` de una línea que dice cuándo consultar la nota). La primera marca de Ralph la escribe el loop al cerrar la hoja con `concilio vault marcar`.