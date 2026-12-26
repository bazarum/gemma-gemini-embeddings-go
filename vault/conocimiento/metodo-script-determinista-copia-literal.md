---
name: metodo-script-determinista-copia-literal
description: "Consultar al producir material que se copia palabra por palabra desde ficheros fuente (corpus, literales, extractos): generador determinista que solo rebana los ficheros fuente, nunca copia ni redacción manual."
metadata:
  # tipo permitido: spec|decision|metodologia|pitfall|referencia|workflow|interfaz|pantalla|evidencia|historia
  tipo: metodologia
  marcas:
    - {id: 270d3dedbca1, tipo: mencion, loop: 0, fecha: 2026-12-26T10:44:55.217143Z, objetivo: build-the-embeddings-search-example-buil, tarea: "06"}
  ultima_marca: 2026-12-26T10:44:55.217143Z
  ultimo_uso_loop: 0
---

# Generador determinista para material copiado palabra por palabra

Metodología destilada de la tarea «06. Corpus literal de 72 textos con
criterios de fragmentación» (`stream-1/06`) del objetivo
build-the-embeddings-search-example-buil: cuando el producto es una copia
literal de ficheros fuente, el mecanismo de producción debe impedir la invención
de texto por construcción, no por promesa.

## El problema (P1)

`testdata/corpus.jsonl` exige 72 textos copiados literalmente de
`testdata/sources/`, con la regla de `AGENTS.md` de que su `text` nunca se
escribe, traduce, corrige ni descarga de nuevo. Copiar a mano ese material
deja la literalidad a la disciplina de quien copia: basta una palabra retocada
o un párrafo re-fluido para romper la regla sin que nadie lo note. Un generador
determinista invierte la carga: si el programa solo lee los ficheros fuente y
emite rebazos de lo leído, la literalidad es un teorema, no una comprobación
posterior.

## Regla aprendida

1. **El generador rebana, no escribe.** El script que produce el corpus lee los
   ficheros fuente y corta intervalos ya existentes (párrafos, frases,
   funciones completas con su comentario de cabecera); no contiene ningún
   literal de texto propio. Propiedad a verificar en el script: todo texto
   emitido sale de una lectura de `testdata/sources/`, y los índices de corte
   se eligen por criterios mecánicos (límites de párrafo o frase, conteo de
   palabras dentro de bounds), nunca por gusto.
2. **Determinista y efímero en su forma, destilado el patrón.** El script vive
   en `.ralph/tmp/` (o similar, fuera del repo): no se compromete porque es
   desechable, pero se destila el patrón —«generador que solo rebana fuentes»—
   porque es reutilizable. La reproducibilidad se apoya en que, ante las mismas
   fuentes, el generador emite el mismo corpus.
3. **La literalidad se sigue verificando después.** El generador no sustituye a
   los tests: la suite (`internal/corpus/corpus_test.go`,
   `TestCorpusTextIsLiteralInSource`) comprueba que cada `text` es subcadena
   literal del fichero que declara `file`. El generador hace que la propiedad
   se cumpla por construcción; el test la sigue asiendo en cada ejecución.
4. **Cortar en límites existentes, sin solapar.** Los cortes de fragmento caen
   en fronteras de párrafo o frase que ya existen en el fichero fuente, y dos
   fragmentos del mismo fichero no se solapan: es lo que permite que el test de
   literalidad pase para cada línea a la vez.

## Evidencia

- `plan/build-the-embeddings-search-example-buil/stream-1/06.md`, subtarea de
  copiado: `testdata/corpus.jsonl` (72 líneas, commit `871c60f`) generado por
  script determinista que «no escribe texto nuevo, solo se rebanan los
  ficheros fuente»; bounds 80–400 palabras, no solape en `es`/`en` y funciones
  íntegras con comentario de cabecera en `go`, todo verificado con chequeo
  previo a la emisión.
- `AGENTS.md`: regla de literalidad — `testdata/corpus.jsonl` solo contiene
  texto copiado palabra por palabra de `testdata/sources/`; nunca se escribe,
  traduce, corrige ni descarga texto para él.
- Producto commiteado verificable: `testdata/corpus.jsonl` (commit `871c60f`)
  y `internal/corpus/corpus_test.go` (commit `f9dc540`) con la aserción de
  literalidad como subcadena contra los ficheros fuente.

## Referencias

- `docs/specs/03-medicion.md`, sección «Colección» (fuente de verdad de los
  campos y bounds del corpus; el vault no la copia).
- `vault/conocimiento/metodo-reglas-de-datos-verificables-por-test.md`: el
  generador garantiza la propiedad por construcción; esa nota garantiza que se
  detecte si se rompe, en cada ejecución.
- `vault/conocimiento/pitfalls-literalidad-y-fuente-unica-de-literales.md`:
  misma preocupación por la literalidad de los textos, aplicada a los literales
  de prefijo copiados de la spec 02.