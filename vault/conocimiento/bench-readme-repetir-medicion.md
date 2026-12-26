---
name: bench-readme-repetir-medicion
description: Read before editing the README bench sections ("The benchmark", "Repeating the measurement", "The figures") or repeating the real measurement: model check, green go test, `bench -latency`, then a second pass to another -out that asks for zero vectors because the cache satisfies the searches.
metadata:
  tipo: workflow
---

# Repetir la medición de `bench`: el paso a paso documentado

Flujo de trabajo de la tarea 11 del objetivo `write-the-bench-code-finish-bench-as-des`: cómo repite la medición real `bench`, tal como el README lo documenta. Las fuentes estables son [`docs/specs/05-benchmark.md`](../../docs/specs/05-benchmark.md) y [`docs/specs/06-real-measurement.md`](../../docs/specs/06-real-measurement.md); este fichero solo resume el paso a paso y dónde está documentado.

## El paso a paso

1. **Comprobación del modelo**: `ollama --version` es 0.40.4 o posterior y `ollama show embeddinggemma-2:270m-q8_0-text` dice `Q8_0` (la longitud de embedding 512 es interna; `/api/embed` devuelve 768 dimensiones). Gemini no se descarga: necesita `GEMINI_API_KEY` en el entorno. Spec 06, sección 1.
2. **`go test ./...` en verde antes de medir**: además de `git status` limpio y un `search` con cada modelo que devuelve resultados sensatos, y sin otro programa pesado corriendo (cambiaría la latencia). Spec 06, sección 2 («Before measuring»).
3. **Medir**: `go run . bench -latency`.
4. **Segunda pasada sin pedir vectores**: `go run . bench -out /tmp/bench-again` (otro `-out`). Usa la misma caché, deja intactos los primeros resultados y **pide cero vectores**: los textos ya tienen su vector completo en caché, así que la caché satisface todas las búsquedas sin llamar a los modelos (ver `cache-key-sha256.md` y `un-vector-completo-tamanos-derivados.md`). Debe dar los mismos hits (criterio D2 de la spec 06).
5. **Commit de `results/` sin editarlo.** Si algo falla en el programa, se arregla con un test y se repite la medición; un mal resultado no es un fallo. Spec 06, secciones 3 y 4.

Con colección privada: `go run . bench -data ~/my-collection -out ~/my-collection/results -allow-cloud`, tras buscar en los textos contraseñas, claves y tokens. Spec 06, sección 5 (y spec 04).

## El aviso de `fake`

`fake` no combina con otros modelos y necesita `-out`; su informe empieza con «Fake model: these figures measure nothing» y `results/` solo guarda mediciones reales (spec 05, línea 22). El README lo documenta en la sección «The benchmark».

## Dónde está documentado

- `README.md`, sección «The benchmark»: qué mide `bench` y sus opciones (`-models`, `-data`, `-out`, `-allow-cloud`, `-latency`, `-gemini-price`), con el aviso de `fake`.
- `README.md`, sección «Repeating the measurement»: el paso a paso anterior, siguiendo la spec 06.
- `README.md`, sección «The figures»: tamaño de la muestra (72 documentos y 60 preguntas) y enlace a `results/`; las cifras reales llegan con la medición del autor (criterio D3 de la spec 06).

## Evidencia

- `README.md` secciones «The benchmark», «Repeating the measurement» y «The figures»: commit 131bd06 (verificado con `git log --oneline -3 -- README.md`).
- `docs/specs/05-benchmark.md` línea 22: «`fake` cannot be combined with other models and needs `-out`. Its report starts with "Fake model: these figures measure nothing". `results/` only holds real measurements.»
- `docs/specs/06-real-measurement.md`: criterio D1 (línea 63, `results/results.json` y `results/summary.md` en el repo con las versiones y el digest del modelo), sección 3 («It ask for no vectors and give the same hits», línea 40) y D2 (línea 64).

## Alta (hoja de construcción, tarea 11)

Nota creada en esta iteración de Ralph, siguiendo el contrato de alta de `ralph-loop skills maestro review` (plantilla «Crear»): se contrastó la ruta libre con `concilio vault parecidas conocimiento/cache-key-sha256.md --incluir-historia --limit 5 --json` (5 candidatas, mejor score 0.646; ninguna cubre la documentación del README de `bench` ni el paso a paso de la spec 06; `cache-key-sha256.md` cubre la clave de caché, no el flujo de repetición). El reparto pedido se consulta igual que en las hojas hermanas: los runbooks y specs de reparto (`runbooks/partir-notas-grandes.md`, `spec/vault/convencion-tipo-de-documento.md`) no existen en este repositorio, así que no hubo reparto que aplicar. La primera marca la escribe Ralph al cerrar la hoja con `concilio vault marcar`.
