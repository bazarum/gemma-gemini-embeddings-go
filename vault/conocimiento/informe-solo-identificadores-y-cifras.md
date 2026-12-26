---
name: informe-solo-identificadores-y-cifras
description: "Read before changing the bench report (internal/eval/report.go) or its tests: results.json and summary.md carry only identifiers and figures — no question or document text, no titles, no file names — and their absence of testdata/ literals is verified by grepping testdata literals over the output."
metadata:
  tipo: decision
  marcas:
    - {id: aa367bfa0128, tipo: mencion, loop: 0, fecha: 2026-12-26T13:32:03.127935Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "11"}
  ultima_marca: 2026-12-26T13:32:03.127935Z
  ultimo_uso_loop: 0
---

# El informe solo lleva identificadores y cifras

Fuente de verdad: [spec 05](../../docs/specs/05-benchmark.md) línea 64
(«Neither has the text of any question or document») y su tarea 3 «Report and
options» (línea 82).

## La regla

`results.json` y `summary.md` **solo llevan identificadores y cifras**:

- ni el texto de ninguna pregunta ni de ningún documento,
- ni títulos,
- ni nombres de fichero.

Lo que sí llevan, según la línea 64: metadatos de la ejecución (`run`), los
identificadores y rangos por pregunta, y métricas (hits `n/total`, MRR,
latencia, coste, tamaño). Un lote fallido se reporta también por
identificador, nunca por contenido
([limites-lotes-bench.md](limites-lotes-bench.md)).

## Ancla de código

`internal/eval/report.go` — `Summary`, `SummaryRow` y `WriteReport`
(commits 7e26d19, c64eb73, 89dcf0e). `WriteReport` solo serializa los
campos de `Summary`: métricas agregadas por segmento, latencia, coste y
tamaño. Nunca recibe ni copia textos de `testdata/`, así que el informe
jamás serializa textos, títulos, nombres de fichero ni preguntas.

## Verificación de ausencia

La ausencia de literales de `testdata/` en la salida se verifica con un
grep de literales de `testdata/corpus.jsonl` (títulos y textos) y de
`testdata/queries.jsonl` (preguntas) sobre `results.json` y `summary.md`:
ningún literal debe aparecer. Ojo con el matiz de
[method-data-rules-as-tests.md](method-data-rules-as-tests.md): el grep
sobre el fichero fuente prueba ausencia porque `report.go` no contiene
textos de `testdata/`; un grep que coincidiera con comentarios que
explican la regla no probaría nada — aquí el fichero analizado es la
salida generada, no el código.

## Alta

Hoja de construcción de la review maestro de la tarea 11 del objetivo
`write-the-bench-code-finish-bench-as-des` (plantilla de alta de Ralph; la
primera marca la escribe Ralph al cerrar la hoja).

Related: [eval-metrics-and-thresholds.md](eval-metrics-and-thresholds.md)
(cómo se leen las métricas del informe),
[method-data-rules-as-tests.md](method-data-rules-as-tests.md) (reglas de
datos como tests y el matiz del grep).
