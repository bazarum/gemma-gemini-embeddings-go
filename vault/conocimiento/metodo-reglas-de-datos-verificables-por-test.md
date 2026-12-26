---
name: metodo-reglas-de-datos-verificables-por-test
description: "Consultar al verificar propiedades de datos (bounds, conteos, literalidad, unicidad): escribirlas como test ejecutable en la propia suite y que el juez se apoye en comandos concretos, no en inspección manual."
metadata:
  # tipo permitido: spec|decision|metodologia|pitfall|referencia|workflow|interfaz|pantalla|evidencia|historia
  tipo: pitfall
  marcas:
    - {id: 7eb6f091629a, tipo: mencion, loop: 0, fecha: 2026-12-26T10:50:34.87763Z, objetivo: build-the-embeddings-search-example-buil, tarea: "07"}
    - {id: 9e646aab0314, tipo: mencion, loop: 0, fecha: 2026-12-26T10:44:18.253567Z, objetivo: build-the-embeddings-search-example-buil, tarea: "06"}
  ultima_marca: 2026-12-26T10:50:34.87763Z
  ultimo_uso_loop: 0
---

# Reglas de datos verificables por test, no por inspección manual

Pitfall destilado de la tarea «06. Corpus literal de 72 textos con criterios de
fragmentación» (`stream-1/06`) del objetivo
build-the-embeddings-search-example-buil: la forma de comprobar reglas de datos
(`testdata/corpus.jsonl`) determina si se sostienen en cada ejecución o solo en
la revisión puntual.

## El problema (P1)

Las propiedades del corpus —72 líneas, 24 por grupo, bounds de 80 a 400
palabras, literalidad de cada `text` en su fichero fuente, `id` únicos, y que
cada fichero `go` contenga al menos una línea que empieza por `func `— son
reglas de datos, no impresiones. Si quedan en prosa, alguien las comprueba una
vez con `grep` a mano y pasan desapercibidas en el siguiente cambio; si se
escriben como test ejecutable, fallan solas en `go test ./...` cada vez que el
dato se desvía.

## Regla aprendida

1. **Toda propiedad del dato es una aserción.** Bounds, conteos por grupo,
   literalidad (el `text` aparece como subcadena literal en el fichero que
   declara `file`) y unicidad de `id` se codifican como tests con nombre
   explícito en la suite del propio paquete (`internal/corpus/corpus_test.go`),
   leyendo el dato real (`../../testdata/corpus.jsonl`), no valores copiados en
   el test.
2. **Contar dentro del test, no fuera.** La propiedad «el fichero fuente tiene
   al menos una línea que empieza por `func `» se cuenta con `bufio.Scanner`
   dentro de `TestCorpusTextsHaveBounds`, no con `grep -c` en una revisión: el
   conteo vive donde vive el dato que verifica.
3. **El juez repite con comandos concretos, no re-inspecciona.** La subtarea
   `[juez]` no sustituye la inspección manual: verifica con
   `wc -l < testdata/corpus.jsonl` (72), `grep -c` por grupo (24 cada uno) y
   `go test -v ./internal/corpus/` comprobando que cada test pasa por nombre
   (`TestCorpusTextIsLiteralInSource`, `TestCorpusLinesHaveRequiredFields`,
   `TestCorpusTextsHaveBounds`). Comando reproducible por nombre de test, no
   juicio manual sobre el contenido.
4. **La suite donde corre el toolchain.** Las pruebas viven en el paquete
   (`internal/corpus/`), nunca en `testdata/`, que `go test ./...` excluye: una
   regla de datos sin ejecución en la rama no es una regla.
5. **Respuestas compartidas: punteros, no igualdad.** En datasets donde los
   ítems pueden compartir respuesta (por ejemplo, 60 preguntas cuyo texto
   correcto puede repetirse entre las 15 de un grupo), cada ítem lleva `id`
   propio y `answer_id`/`group_id` son punteros (mismo valor entre sí) al `id`
   del texto correcto, que puede repetirse entre ítems. No se exige en ningún
   test la igualdad `id == answer_id == group_id`: esa igualdad solo tiene
   sentido si los `id` fuesen los propios textos, y combinada con `id` únicos
   y un único texto correcto por grupo es incompatible (15 `id` idénticos
   romperían la unicidad y el propio test fallaría). El test comprueba la
   existencia del puntero y que su destino coincide con la etiqueta del grupo,
   no que el `id` de la pregunta coincida con el suyo.
6. **Criterios de revisión: grep a código ejecutable y cifras recalculadas.**
   Un `grep -c` de ausencia («el código no contiene la igualdad X», esperado
   0) no es fiable sobre el fichero fuente completo: también matchea los
   comentarios que documentan que la regla no se exige, y devuelve falso
   positivo. El patrón de ausencia debe apuntar a código ejecutable (la
   aserción del test, no el texto del fichero), o el resultado interpretarse
   línea a línea. Y toda cifra fijada en un criterio se valida
   aritméticamente contra la spec citada y contra el propio criterio antes de
   fijarla: si el criterio dice «7 por grupo» en 4 grupos, el total es 7×4=28;
   un total incompatible («42 en total») delata una cifra fijada sin recalcular
   y debe corregirse contra la spec, no contra el dato.

## Evidencia

- `plan/build-the-embeddings-search-example-buil/stream-1/06.md`, sección
  «Restricciones»: bounds de 80 a 400 palabras y conteo de líneas `func ` con
  `bufio.Scanner` declarados como aserción en `internal/corpus/corpus_test.go`
  («no por inspección manual con `grep -c`»); commit `f9dc540`.
- `plan/build-the-embeddings-search-example-buil/stream-1/06.md`, subtarea
  `[juez]`: verificación con `wc -l`, `grep -c` por grupo y
  `go test -v ./internal/corpus/` por nombre de test; evidencia del juez con
  los tres tests en PASS y `git diff --exit-code testdata/sources/` sin
  diferencia.
- Producto commiteado verificable: `internal/corpus/corpus_test.go` (commit
  `f9dc540`) con los tres tests que leen `testdata/corpus.jsonl` y asiertan
  literalidad, claves exactas, bounds y conteo de `func ` dentro del propio
  test; `testdata/corpus.jsonl` (commit `871c60f`).
- Tarea 07 del mismo objetivo (`plan/build-the-embeddings-search-example-buil/`,
  `stream-1/07.md`): el Objetivo (línea 9) exige `id` único por pregunta con
  `answer_id`/`group_id` apuntando al `id` del texto correcto, y «Objeciones de
  modelos» (línea 19) documenta el veto del guardián por condiciones
  incompatibles: `id` únicos + igualdad `id == answer_id == group_id` + un
  único texto correcto por grupo a la vez. Producto commiteado:
  `testdata/queries.jsonl` (commit `ec32886`) con 60 `id` únicos
  (`es-es-01`…`code-15`) y `answer_id`=`group_id` apuntando a
  `testdata/corpus.jsonl`; `internal/queries/queries_test.go` (commit
  `efabc87`) con `TestQueriesHaveRequiredFields` sin ninguna igualdad y sus
  comentarios de las líneas 105 y 107 que documentan que la igualdad no se
  exige porque los punteros pueden repetirse.
- Regla 6 (grep de ausencia y cifra sin recalcular), misma tarea 07:
  `stream-1/07.md` criterios del `[juez]` (línea 55: grep de igualdad → 0 y
  «42» `literal`) y su Evidence de veredicto APROBADO (línea 56, desviaciones
  1 y 2 a favor); Restricciones línea 24 («42 en total», incompatible con sus
  propios «7 por grupo»); spec `docs/specs/03-medicion.md` línea 37 («En cada
  grupo, 7 usan palabras del texto…»). Producto commiteado:
  `grep -c 'answer_id == group_id\|id == answer_id' internal/queries/queries_test.go`
  (commit `efabc87`) devuelve 2, no 0, porque matchea los comentarios de las
  líneas 4 y 105 que documentan que la igualdad NO se exige; y
  `grep -c '"style": "literal"' testdata/queries.jsonl` (commit `ec32886`)
  devuelve 28 = 7×4, no 42.

## Referencias

- `AGENTS.md`: `go build ./...`, `go vet ./...` y `go test ./...` deben pasar
  antes de cerrar una tarea; `go test ./...` es el mecanismo de repetición.
- `docs/specs/03-medicion.md`, sección «Colección» (fuente de verdad de los
  bounds y campos; el vault no la copia).
- `vault/conocimiento/metodo-inventario-real-antes-de-cantidades.md`: verifica
  el inventario antes de fijar cantidades; esta nota verifica las cantidades
  fijadas, en cada ejecución.
- `docs/specs/03-medicion.md`, sección «Preguntas»: 60 preguntas, una sola
  respuesta correcta cada una, congeladas en un commit antes de ejecutar ningún
  modelo (fuente de verdad de la regla 5; el vault no la copia).