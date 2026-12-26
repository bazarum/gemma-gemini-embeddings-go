---
name: cache-key-sha256
description: Read before touching the embed cache or its key in internal/eval/cache.go — the key is a SHA-256 of model + dimension + exact prefixed text, so any change misses (C3), and a corrupt or wrong-size file counts as missing.
metadata:
  tipo: referencia
  marcas:
    - {id: 2cc046813d96, tipo: mencion, loop: 0, fecha: 2026-12-26T13:26:45.409Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "04"}
  ultima_marca: 2026-12-26T13:26:45.409Z
  ultimo_uso_loop: 0
---

# Clave de caché: SHA-256 de modelo, dimensión y texto exacto

Referencia de la tarea 04 del objetivo `write-the-bench-code-finish-bench-as-des` (spec 05, `docs/specs/05-benchmark.md`, sección "Cache"): la clave con la que la caché de vectores de `internal/eval/cache.go` identifica cada vector.

## La clave

- La clave es el SHA-256 de tres datos unidos: el nombre del modelo, el número de dimensiones pedidas y el texto exacto enviado, **prefijo incluido** (`cacheKey` en `internal/eval/cache.go`, líneas 31–43: `sha256` de `fmt.Sprintf("%s\x00%d\x00%s", modelName, dim, embed.TextString(t))`, con `TextString` como única función de prefijos).
- El nombre del fichero es la clave en hex bajo `<cacheDir>/<modelo>/<kind>/<clave>.vec`, así que ningún identificador, título ni texto aparece en la caché.
- Consecuencia (criterio C3): cambiar un carácter del texto, su título o su prefijo vuelve a pedir el vector; cambiar nada no pide ninguno.
- Un fichero corrupto, o con un tamaño incorrecto (que no decodifica a `dim` valores float32), cuenta como missing: el texto se pide otra vez al embedder y el fichero se sobrescribe (`readCache`).
- Solo se almacena el vector completo; los tamaños menores se derivan de él con `vector.Truncate` (ver `un-vector-completo-tamanos-derivados.md`).

## Evidencia

- Spec 05 (`docs/specs/05-benchmark.md`, sección "Cache"): "The key is a SHA-256 of the model, the number of dimensions requested and the exact text sent, prefix included [...] A corrupt file, or one with the wrong size, counts as missing." Criterio C3 en la misma spec.
- Producto commiteado: `internal/eval/cache.go` líneas 31–43 (commit d0b8614), con `cacheKey` y `cachePath`.
- `TestCacheKeyC3` en `internal/eval/bench_test.go`: pasa una primera vez (1 petición), repetir sin cambios no pide nada, y cambiar el body, el título o el prefijo (`Kind`) vuelve a pedir; `TestCacheCorruptOrWrongSizeCountsAsMissing` cubre el fichero corrupto o de tamaño incorrecto.

## Alta (hoja de construcción, tarea 04)

Nota creada en esta iteración de Ralph. El reparto pedido se consultó con `concilio vault leer runbooks/partir-notas-grandes.md spec/vault/convencion-tipo-de-documento.md --sin-registrar --json`: esos runbooks y specs no existen en este repositorio (error `vault document "runbooks/partir-notas-grandes.md" not found`), así que no hubo reparto que aplicar; el frontmatter sigue la convención de las notas existentes de `vault/conocimiento/` (tipo en `metadata.tipo`, `name` en kebab-case, `description` de una línea que dice cuándo consultar la nota). La primera marca de Ralph la escribe el loop al cerrar la hoja con `concilio vault marcar`. No se amplió `limites-lotes-bench.md`: la clave de caché es un tema distinto, una preocupación por entrada.