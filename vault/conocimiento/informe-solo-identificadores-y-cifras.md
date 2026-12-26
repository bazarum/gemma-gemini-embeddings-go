---
name: informe-solo-identificadores-y-cifras
description: "Read before changing the bench report (internal/eval/report.go, main.go writeResults, summary.md, results.json): the report and bench output carry only identifiers and figures — no question or document text, no titles, no filenames — and their absence is verified by grep and tests."
metadata:
  tipo: decision
  marcas:
    - {id: aa367bfa0128, tipo: mencion, loop: 0, fecha: 2026-12-26T13:32:03.127935Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "11"}
  ultima_marca: 2026-12-26T13:32:03.127935Z
  ultimo_uso_loop: 0
---

# El informe solo lleva identificadores y cifras

Fuentes de verdad: [spec 05](../../docs/specs/05-benchmark.md) línea 64
(«Neither has the text of any question or document») y su tarea 3 «Report and
options» (línea 82); y [spec 04](../../docs/specs/04-local-collection.md)
(sección «Privacy», criterio B4).

## La regla

El informe de bench —`results.json`, `summary.md` y lo que `bench` imprime por
stdout/stderr— **solo lleva identificadores y cifras**:

- ni el texto de ninguna pregunta ni de ningún documento,
- ni títulos,
- ni nombres de fichero (ni los de `-data`).

Lo que sí llevan, según la línea 64: metadatos de la ejecución (`run`), los
identificadores y rangos por pregunta, y métricas (hits `n/total`, MRR,
latencia, coste, tamaño); más el modelo elegido, el número de documentos y de
preguntas, la tabla por grupo (nombre de grupo leído de `-data`, más sus
cifras) y la nota de omisión de Gemini sin `-allow-cloud`. Un lote fallido se
reporta también por identificador, nunca por contenido
([limites-lotes-bench.md](limites-lotes-bench.md)).

Los grupos son identificadores: son los nombres de grupo tal como vienen en
las queries de `-data`, no los textos ni las preguntas.

## Anclas de código

- `internal/eval/report.go` — `Summary`, `SummaryRow` y `WriteReport`
  (commits 7e26d19, c64eb73, 89dcf0e). `WriteReport` solo serializa los
  campos de `Summary`: métricas agregadas por segmento, latencia, coste y
  tamaño. Nunca recibe ni copia textos de `testdata/`, así que el informe
  jamás serializa textos, títulos, nombres de fichero ni preguntas.
- `main.go` — `writeResults` (commit 9d4d20e): serializa `results.json` desde
  el struct `benchResult` y construye `summary.md` con un `strings.Builder`
  donde solo se escriben cifras y nombres.
- La caché de vectores (`<out>/.cache`) tampoco copia textos: guarda hashes y
  vectores, no el material de la colección.

## Verificación de ausencia

- Grep de ausencia: ningún literal de `testdata/corpus.jsonl` (títulos y
  textos) ni de `testdata/queries.jsonl` (preguntas) debe aparecer en
  `results.json` ni en `summary.md`. Ojo con el matiz de
  [method-data-rules-as-tests.md](method-data-rules-as-tests.md): el grep
  sobre el fichero fuente prueba ausencia porque `report.go` no contiene
  textos de `testdata/`; un grep que coincidiera con comentarios que
  explican la regla no probaría nada — aquí el fichero analizado es la
  salida generada, no el código.
- Test `TestBenchReportHoldsNoTextsTitlesOrQuestionsB4` en `main_test.go`:
  crea un directorio temporal de `-data` con marcadores SECRET en el texto,
  el título y la pregunta de muestra; ejecuta `bench -data -out` con el
  modelo fake y comprueba que stdout, stderr, `results.json`, `summary.md` y
  cada artefacto de caché bajo `-out` no contienen ninguno de los tres
  secretos, y que el informe sí conserva los identificadores y cifras
  esperados (modelo, docs 2, queries 1, grupo "mine").

## Alta

- Tarea 11 del objetivo `write-the-bench-code-finish-bench-as-des`: hoja de
  construcción de la review maestro (plantilla de alta de Ralph; la primera
  marca la escribe Ralph al cerrar la hoja).
- Tarea 10 del mismo objetivo (`stream-1/10.md`, spec 04 criterio B4, commit
  19ced8e): nota creada con el reparto aplicado "si hace falta"; cabía en una
  página sin secciones que extrañar. El frontmatter sigue la convención de
  las notas vigentes de `vault/conocimiento/`.

Related: [eval-metrics-and-thresholds.md](eval-metrics-and-thresholds.md)
(cómo se leen las métricas del informe),
[method-data-rules-as-tests.md](method-data-rules-as-tests.md) (reglas de
datos como tests y el matiz del grep),
[limites-lotes-bench.md](limites-lotes-bench.md) (lotes fallidos por
identificador).