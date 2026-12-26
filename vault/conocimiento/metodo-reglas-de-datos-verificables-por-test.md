---
name: metodo-reglas-de-datos-verificables-por-test
description: "Consultar al verificar propiedades de datos (bounds, conteos, literalidad, unicidad): escribirlas como test ejecutable en la propia suite y que el juez se apoye en comandos concretos, no en inspección manual."
metadata:
  # tipo permitido: spec|decision|metodologia|pitfall|referencia|workflow|interfaz|pantalla|evidencia|historia
  tipo: pitfall
  marcas:
    - {id: 9e646aab0314, tipo: mencion, loop: 0, fecha: 2026-12-26T10:44:18.253567Z, objetivo: build-the-embeddings-search-example-buil, tarea: "06"}
  ultima_marca: 2026-12-26T10:44:18.253567Z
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

## Referencias

- `AGENTS.md`: `go build ./...`, `go vet ./...` y `go test ./...` deben pasar
  antes de cerrar una tarea; `go test ./...` es el mecanismo de repetición.
- `docs/specs/03-medicion.md`, sección «Colección» (fuente de verdad de los
  bounds y campos; el vault no la copia).
- `vault/conocimiento/metodo-inventario-real-antes-de-cantidades.md`: verifica
  el inventario antes de fijar cantidades; esta nota verifica las cantidades
  fijadas, en cada ejecución.