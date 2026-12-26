---
name: informe-solo-identificadores-y-cifras
description: Read before touching the bench report (main.go writeResults, summary.md, results.json): the report never includes texts, titles, filenames or questions, only identifiers and figures (B4, spec 04).
metadata:
  tipo: decision
---

# El informe de bench solo lleva identificadores y cifras

Decisión de la tarea 10 del objetivo `write-the-bench-code-finish-bench-as-des` (spec 04, `docs/specs/04-local-collection.md`, "Privacy", criterio B4): el informe de bench —`results.json`, `summary.md` y lo que `bench` imprime por stdout/stderr— nunca incluye textos, títulos, nombres de fichero ni preguntas; solo identificadores y cifras.

## La regla

- El informe se emite en `writeResults` (`main.go`): serializa `results.json` desde el struct `benchResult` y construye `summary.md` con un `strings.Builder` donde solo se escriben cifras y nombres.
- Qué lleva, y por eso qué no puede llevar: modelo elegido, número de documentos, número de preguntas, Hits@1, Hits@5, suma de MRR, tabla por grupo (nombre de grupo leído de `-data`, más sus cifras) y la nota de omisión de Gemini sin `-allow-cloud`. Nada más.
- Los grupos son identificadores: son los nombres de grupo tal como vienen en las queries de `-data`, no los textos ni las preguntas.
- Los documentos y las preguntas de la colección nunca aparecen en el informe: ni el texto del chunk, ni el título, ni el `question`, ni los nombres de fichero de `-data`.
- La salida por consola de `bench` tampoco lleva contenido: solo el aviso de conteo antes de la nube ("N texts ... would be sent to the Gemini API") y la línea final "wrote <out>/results.json and <out>/summary.md".
- La caché de vectores (`<out>/.cache`) tampoco copia textos: guarda hashes y vectores, no el material de la colección.

## Evidencia

- Spec 04, criterio B4: el informe no debe exponer el contenido de la colección; solo identificadores y cifras.
- `main.go`: `writeResults` (commit 9d4d20e) emite únicamente las cifras del struct, el nombre del modelo, los grupos y la nota de omisión.
- `TestBenchReportHoldsNoTextsTitlesOrQuestionsB4` en `main_test.go`: crea un directorio temporal de `-data` con marcadores SECRET en el texto, el título y la pregunta de muestra; ejecuta `bench -data -out` con el modelo fake y comprueba que stdout, stderr, `results.json`, `summary.md` y cada artefacto de caché bajo `-out` no contienen ninguno de los tres secretos, y que el informe sí conserva los identificadores y cifras esperados (modelo, docs 2, queries 1, grupo "mine").

## Alta (hoja de construcción, tarea 10)

Nota creada en esta iteración de Ralph, mediante el alta de Ralph para el par `write-the-bench-code-finish-bench-as-des` / tarea 10 (stream-1/10.md). El reparto se aplicó "si hace falta": la nota cabe en una página, sin secciones que extrañar, así que no requirió reparto. El frontmatter sigue la convención de las notas vigentes de `vault/conocimiento/` (tipo en `metadata.tipo`, `name` en kebab-case, `description` de una línea que dice cuándo consultar la nota), igual que `dedup-doc-unico-mejor-rank.md`, creada con el mismo criterio en la hoja anterior de esta tarea. La primera marca de Ralph queda escrita por el loop al cerrar esta hoja.