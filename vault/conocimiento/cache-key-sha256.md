---
name: cache-key-sha256
description: Read before touching the embed cache or its key in internal/eval/cache.go — the key is a SHA-256 of model + dimension + exact prefixed text, so any change misses (C3), and a corrupt or wrong-size file counts as missing.
metadata:
  tipo: referencia
  marcas:
    - {id: 2cc046813d96, tipo: mencion, loop: 0, fecha: 2026-12-26T13:26:45.409Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "04"}
    - {id: e568202e356a, tipo: mencion, loop: 0, fecha: 2026-12-26T14:06:49.168502Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "10"}
  ultima_marca: 2026-12-26T14:06:49.168502Z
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

## Ampliación (hallazgo B1/B2, tarea 10): el directorio de caché de bench es `<out>/.cache`

Ampliación de la tarea 10 del mismo objetivo (`write-the-bench-code-finish-bench-as-des`, `plan/…/stream-1/10.md`), sobre spec 04 (`docs/specs/04-local-collection.md`). El cuerpo anterior queda intacto; esto añade dónde vive la caché cuando bench la usa.

- En `bench` el directorio de caché de `CachedEmbed` es siempre `<out>/.cache`, nunca `results/` a secas: `main.go` define `cacheDirName = ".cache"` (línea 46) y llama a `eval.CachedEmbed` con `filepath.Join(out, cacheDirName)` (línea 294), donde `out` es la bandera `-out` (por defecto `results/`).
- Por eso, con un `-out` apuntando fuera del repo, el informe y su caché quedan fuera del repo (criterio B1 de la spec 04): `bench -data TMP -out TMP/results` escribe `results.json`, `summary.md` y `.cache/<modelo>/…` bajo `TMP/results`.
- Y `-data` sin `-out` termina con error y no escribe nada (criterio B2): `-data` exige un `-out` explícito (`main.go`, líneas 235–238, "`-data requires -out`…"), así que un resultado privado nunca cae en `results/` del repo por omisión.
- Evidencia: `main.go` (banderas `-data`/`-out` y `cacheDirName = ".cache"`, commit 3fe51c6) y spec 04 (`docs/specs/04-local-collection.md`, criterios B1 y B2: "The vector cache goes inside `-out`", "With a temporary folder and the fake model, `bench -data -out` writes the report outside the repo", "`-data` without `-out` is an error and writes nothing").

Nota de proceso: esta ampliación se encola desde la síntesis de la review maestro de la tarea 10 (`10-review-inventario.md`, vacío B1/B2 sobre la ubicación de la caché); el cuerpo de esta nota se conservó byte a byte y solo se añadió esta sección.