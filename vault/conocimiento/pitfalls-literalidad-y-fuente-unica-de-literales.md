---
name: pitfalls-literalidad-y-fuente-unica-de-literales
description: "Consultar antes de copiar cualquier literal normativo (prefijos, corpus, queries) en documentos o código: se copia al pie de la letra de su fuente única designada (spec 02 e internal/embed para prefijos, testdata/sources/ para el corpus) y se verifica con grep -F o test de subcadena, nunca se reescribe."
metadata:
  # tipo permitido: spec|decision|metodologia|pitfall|referencia|workflow|interfaz|pantalla|evidencia|historia
  tipo: pitfall
  marcas:
    - {id: 36dd80c31a1d, tipo: mencion, loop: 0, fecha: 2026-12-26T10:14:50.22348Z, objetivo: "02. Prefijos literalmente según spec 02", tarea: stream-1/02}
    - {id: 507a915a3743, tipo: mencion, loop: 0, fecha: 2026-12-26T10:15:05.606693Z, objetivo: build-the-embeddings-search-example-buil, tarea: "02"}
    - {id: e648cdece2d9, tipo: mencion, loop: 0, fecha: 2026-12-26T10:43:38.114911Z, objetivo: build-the-embeddings-search-example-buil, tarea: stream-1/08}
  ultima_marca: 2026-12-26T10:43:38.114911Z
  ultimo_uso_loop: 0
---

# Literalidad y fuente única de los literales

Pitfall destilado de la tarea «02. Prefijos literalmente según spec 02»
(`stream-1/02`), tras las dos correcciones de literalidad registradas en su
sección «Objeciones de <sabio>» y la designación de fuente única anticipada en
`stream-1/01`. La regla se generalizó tras la review de la tarea 08: la
misma literalidad rige todo literal normativo, no solo los prefijos.

## El problema (P1)

Al redactar documentos a partir de `docs/specs/02-arquitectura.md`, los
literales de prefijo copiados en prosa divergieron dos veces del literal de la
spec 02. El caso concreto: el happy path de la tarea 02 propuso para un
documento sin título un suelto `text: {contenido}`, un prefijo distinto del
literal que fija la spec (`title: none | text: {content}`, sección «Prefijos»,
tabla de `docs/specs/02-arquitectura.md`, commit 73cf15c). El mismo criterio de
divergencia se anticipó ya en la tarea 01, que corrigió el riesgo copiando los
literales exactos de la spec y prohibiendo variarlos.

El riesgo es silencioso: un literal «casi igual» (renombrar el campo al español,
recortar el `title: none |`) sigue pareciendo correcto a quien lee el documento
y rompe el criterio A5, que exige el texto exacto que recibe cada modelo.

## Reglas aprendidas

1. **Copiar al pie de la letra (P1).** Los literales de prefijo se copian de la
   tabla «Prefijos» de `docs/specs/02-arquitectura.md` sin renombres, traducciones
   ni recortes: `task: search result | query: {content}`,
   `task: code retrieval | query: {content}` y `title: {title} | text: {content}`,
   con `none` si no hay título (o sea `title: none | text: {content}`, jamás un
   suelto `text: {content}`).
2. **Fuente única (D2).** Un literal compartido vive en un solo lugar designado:
   el código de `internal/embed`, la función única de prefijos que fija la spec
   02. Los documentos no lo copian como fuente independiente, solo lo citan
   (designación ya establecida en `stream-1/01`, sección «Objeciones de
   arquitectura»). Así el test A5 compara contra un único literal y no pueden
   divergir dos documentos.
3. **Ambigüedad se declara, no se reinterpret (D3).** Si la spec deja una duda
   (por ejemplo `{content}` frente a un hipotético `{contenido}`), se declara
   como pregunta citando la spec y se resuelve leyendo la spec al pie de la
   letra; nunca se resuelve reinterpretándola. Precedente ya aplicado:
   `vault/conocimiento/embed-contrato-y-prefijos.md` (commit 192dd6d) declara la
   pregunta `{content}`/`{contenido}` en `## Pregunta investigada` y la resuelve
   en `## Conclusión` con el literal `{content}` tal como lo escribe la spec.
4. **Regla transversal (P1, review de 08).** Todo literal normativo —prefijos,
   textos del corpus, queries— se copia de una fuente única designada y se
   verifica con `grep -F` o un test de subcadena; nunca se reescribe:
   - Corpus: `testdata/corpus.jsonl` solo contiene texto copiado palabra por
     palabra de `testdata/sources/`; nada de escribir, traducir, corregir ni
     descargar (regla de AGENTS.md; criterio de extracción de `stream-1/06`).
     La verificación es el test de subcadena `TestCorpusTextIsLiteralInSource`
     en `internal/corpus/corpus_test.go`: cada `text` debe aparecer literal en
     el fichero que declara su campo `file`.
   - Prefijos: fuente designada `internal/embed` y tabla «Prefijos» de la spec
     02, como arriba (regla 1).

   El mismo criterio divergente se repitió reincidente en tres tareas antes de
   generalizarse: 01 (riesgo de divergencia de literales entre documentos, con
   la designación de fuente única y la verificación `grep -F` del juez), 02
   (happy path con un prefijo no literal de la spec 02) y 06 (corpus que
   cualquiera podría «mejorar» reescribiéndolo).

## Evidencia

- `docs/specs/02-arquitectura.md`, sección «Prefijos» (línea 38, commit 73cf15c):
  la tabla con los tres literales y la nota «con `none` si no hay título».
- `vault/conocimiento/embed-contrato-y-prefijos.md` (commit 192dd6d): preguntas
  `{content}`/`{contenido}` y sin-título declaradas citando la spec 02 y
  resueltas literalmente; resuelto sin título: `title: none | text: {content}`.
- `plan/build-the-embeddings-search-example-buil/stream-1/02.md`, sección
  «Objeciones de <sabio>»: correcciones 1 y 2 de literalidad (happy path con el
  suelto `text: {contenido}` corregido al literal de la spec; ambigüedad
  declarada como pregunta citando la spec).
- `plan/build-the-embeddings-search-example-buil/stream-1/01.md`, líneas 9, 21 y
  57: la tarea designa el código de `internal/embed` como fuente única de los
  literales de prefijo, y la objeción de divergencia con modelos/01 quedó
  corregida con esa designación.
- `internal/embed/embedder.go` (commit 05f1114): el stub `prefix` cita los
  literales de la tabla «Prefijos» de `docs/specs/02-arquitectura.md` (línea
  38): el producto del worktree ya trata la spec como fuente única de los
  prefijos.
- `plan/build-the-embeddings-search-example-buil/stream-1/06.md`, líneas 9, 25
  y 51: el corpus se copia literal de `testdata/sources/`, con la regla de
  AGENTS.md como fuente y `TestCorpusTextIsLiteralInSource` como verificación
  de subcadena.
- `AGENTS.md`, línea 26: `testdata/corpus.jsonl` solo contiene texto copiado
  word for word de `testdata/sources/`; nunca se escribe, traduce, corrige ni
  descarga texto.

## Referencias

- Contrato y tabla única de prefijos: [embed-contrato-y-prefijos.md](embed-contrato-y-prefijos.md).
- Spec de referencia: `docs/specs/02-arquitectura.md` (fuente de verdad; el vault no la copia).