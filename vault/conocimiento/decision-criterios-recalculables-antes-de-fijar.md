---
name: decision-criterios-recalculables-antes-de-fijar
description: "Consultar antes de fijar una cifra, un conteo o una igualdad en un criterio de tarea o una restricción: recalcularla contra la spec citada y contra las demás condiciones del propio criterio, y comprobar que todas sean simultáneamente satisfacibles."
metadata:
  # tipo permitido: spec|decision|metodologia|pitfall|referencia|workflow|interfaz|pantalla|evidencia|historia
  tipo: decision
  marcas:
    - {id: 1fb563aa3712, tipo: mencion, loop: 0, fecha: 2026-12-26T10:51:14.553209Z, objetivo: build-the-embeddings-search-example-buil, tarea: "07"}
  ultima_marca: 2026-12-26T10:51:14.553209Z
  ultimo_uso_loop: 0
---

# Criterios recalculables antes de fijar

Decisión destilada de la tarea «07. Preguntas congeladas con id único y
respuesta única» (`stream-1/07`) del objetivo
build-the-embeddings-search-example-buil: los criterios y restricciones de una
tarea se redactan fijando valores concretos, y esos valores fijados pueden
ser incompatibles entre sí o con la spec citada si se escriben sin recalcular.

## La regla

Antes de fijar una cifra, un conteo o una igualdad en un criterio o restricción:

1. **Recalcular contra la spec citada.** La cifra debe coincidir con lo que
   dice la fuente de verdad: si la spec dice «en cada grupo, 7 usan palabras
   del texto» y hay 4 grupos, el total es 7×4=28. Un total distinto («42 en
   total») delata una cifra fijada sin recalcular.
2. **Recalcular contra las demás condiciones del propio criterio.** Un
   criterio que fija «7 `literal` por grupo» y «42 en total» se
   contradice a sí mismo: 42 repartidas entre 4 grupos serían 10,5 por grupo,
   imposible. La aritmética interna del criterio es la primera comprobación.
3. **Comprobar la satisfacibilidad simultánea.** Cuando el criterio fija
   varias condiciones sobre el mismo artefacto (por ejemplo, en un test),
   verificar que todas poder cumplirse a la vez. Condiciones incompatibles
   producen un artefacto que no puede pasar su propia revisión: o el test
   falla, o el criterio se incumple por construcción.

El coste de recalcular es una multiplicación y un sentido común; el coste de
no hacerlo es un veto de revisión o una desviación justificada por el juez.

## Las dos ocurrencias en la tarea 07

- **Condiciones incompatibles vetadas por el guardián.** La revisión 1 de los
  criterios exigía a la vez `id` únicos por pregunta y la igualdad
  `id == answer_id == group_id` en `TestQueriesHaveRequiredFields`, mientras
  fijaba un único texto correcto por grupo (15 preguntas con el mismo
  `group_id` en `es-en` y `code`). Esas condiciones no son simultáneamente
  satisfacibles: 15 `id` idénticos romperían la unicidad y el propio test
  fallaría. El guardián vetó la revisión; la revisión 2 eliminó la igualdad y
  hizo de `answer_id`/`group_id` punteros al `id` del texto correcto en
  `testdata/corpus.jsonl`, que pueden repetirse.
- **Cifra fijada sin recalcular.** El criterio del `[juez]` y las
  Restricciones fijaron «exactamente 7 `literal` por grupo (42 en total)».
  El 42 contradice a la vez la propia regla («7 por grupo» × 4 grupos = 28) y
  la spec 03 («En cada grupo, 7 usan palabras del texto…»). La juez aprobó
  documentando la desviación a favor: los datos cumplen 7 por grupo (28 en
  total), que es la cifra verificable y la del spec.

## Evidencia

- `plan/build-the-embeddings-search-example-buil/stream-1/07.md`,
  «Objeciones de modelos» (línea 19): veto del guardián a la revisión 1 por
  exigir `id` únicos y la igualdad `id == answer_id == group_id` a la vez con
  un único texto correcto por grupo; la revisión 2 sustituye la igualdad por
  punteros.
- `plan/build-the-embeddings-search-example-buil/stream-1/07.md`,
  Restricciones (línea 24): «exactamente 7 `literal` por grupo (42 en total)»,
  cifra incompatible con su propia regla de reparto.
- `plan/build-the-embeddings-search-example-buil/stream-1/07.md`, criterios
  del `[juez]` y su Evidence (líneas 55–56): veredicto APROBADO con las dos
  desviaciones a favor (grep de ausencia que devuelve 2 por los comentarios,
  y `grep -c '"style": "literal"'` = 28, no 42).
- `docs/specs/03-medicion.md` línea 37: «En cada grupo, 7 usan palabras del
  texto y las demás lo dicen de otra forma» (la spec no copia el total; la
  aritmética 7×4=28 la hace quien fija el criterio).
- Producto commiteado verificable: `internal/queries/queries_test.go`
  (commit `efabc87`), con `TestQueriesHaveRequiredFields` que exige `id`
  únicos y no contiene ninguna igualdad `id == answer_id == group_id`; y
  `testdata/queries.jsonl` (commit `ec32886`), con 60 `id` únicos
  (`es-es-01`…`code-15`) y 28 líneas `literal` (7 por grupo).

## Referencias

- `vault/conocimiento/metodo-reglas-de-datos-verificables-por-test.md`: reglas
  5 y 6 de esa nota aplican el contenido concreto de estas dos ocurrencias
  (punteros en vez de igualdad; grep a código ejecutable y cifras
  recalculadas); esta nota generaliza el principio: recalcular antes de fijar.
- `vault/conocimiento/metodo-inventario-real-antes-de-cantidades.md`: verifica
  el inventario antes de fijar cantidades; esta nota verifica las cifras
  fijadas contra la spec y contra el propio criterio.
- `AGENTS.md`: las specs de `docs/specs/` son la fuente de verdad; si una API
  o un criterio no se comporta como una spec dice, se para y se reporta.