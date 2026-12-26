---
name: metodo-inventario-real-antes-de-cantidades
description: "Consultar antes de fijar cantidades en una tarea que consume material congelado (testdata/, fuentes, corpus): verificar con ls/grep el inventario real en la propia rama, porque las cantidades heredadas pueden no sostenerse."
metadata:
  # tipo permitido: spec|decision|metodologia|pitfall|referencia|workflow|interfaz|pantalla|evidencia|historia
  tipo: pitfall
  marcas:
    - {id: f0ef4e214c5c, tipo: mencion, loop: 0, fecha: 2026-12-26T10:43:36.855651Z, objetivo: build-the-embeddings-search-example-buil, tarea: "06"}
  ultima_marca: 2026-12-26T10:43:36.855651Z
  ultimo_uso_loop: 0
---

# Verificar el inventario real antes de fijar cantidades

Pitfall destilado de la tarea «06. Corpus literal de 72 textos con criterios de
fragmentación» (`stream-1/06`) del objetivo
build-the-embeddings-search-example-buil: la tarea pedía 72 textos (24 `es`,
24 `en`, 24 `go`) pero el material congelado solo alcanza para una parte si se
copia literal.

## El problema (P1)

El guardián del método vetó la tarea por satisfacibilidad: la spec pedía 24+24
textos de artículo y 24 funciones, pero los sources congelados aportan solo
4 artículos por idioma y 14 ficheros `.go.txt` con 62 funciones
(«Objeciones de modelos» de `stream-1/06.md`). Las cantidades de la spec o de
una tarea anterior son una promesa, no un dato: si nadie verifica el material
real de la rama antes de fijar la tarea, el veto aparece tarde y la subtarea
deja de ser ejecutable sin inventar ni descargar material.

## Regla aprendida

1. **Verificar antes de fijar cantidades.** Toda tarea que consuma material
   congelado verifica en su propia rama, con `ls`/`grep`/`wc`, lo que el
   material aporta de verdad: cuántos ficheros, cuántas funciones, cuántas
   palabras. Nunca hereda el conteo de otra tarea o de la spec sin re-medir.
2. **Contar lo que se va a exigir.** No basta contar ficheros: si la tarea
   fija bounds (80–400 palabras) o piezas atómicas (funciones íntegras), se
   mide también eso. Aquí: `grep -ro 'func ' testdata/sources/go/ | wc -l` = 62
   y recuento de 403–3380 palabras por artículo, suficiente para fragmentos
   no solapados de 80–400 palabras.
3. **Ajustar los criterios al inventario, no el material.** Si el conteo real
   es menor que el pedido, la corrección va a los criterios de
   fragmentación/extracción (un mismo fichero aporta varias piezas con `id`
   únicos), no a escribir ni descargar material nuevo.

## Evidencia

- `plan/build-the-embeddings-search-example-buil/stream-1/06.md`, sección
  «Objeciones de modelos»: veto del guardián por satisfacibilidad — los
  sources aportan 4 artículos por idioma y 14 `.go.txt` con 62 funciones, no
  los 24+24 y 24 pedidos; corrección con criterios de fragmentación y
  extracción declarados en Restricciones.
- `plan/build-the-embeddings-search-example-buil/stream-1/06.md`, subtarea de
  copiado: inventario re-verificado en la rama antes de fijar bounds —
  `grep -ro 'func ' ... | wc -l` = 62 y recuento de palabras 403–3380 por
  artículo.
- Producto commiteado verificable: `testdata/sources/` (commit `08fa714`) con
  4 artículos en `es/`, 4 en `en/` y 14 `.go.txt` en `go/`;
  `testdata/corpus.jsonl` (commit `871c60f`) con 72 líneas generadas dentro de
  lo que el inventario real permitía.

## Referencias

- `AGENTS.md`, regla de que `testdata/corpus.jsonl` solo contiene texto
  copiado literal de `testdata/sources/` (por eso el ajuste va a los
  criterios, no al material).
- `docs/specs/03-medicion.md`, sección «Colección» (fuente de verdad; el
  vault no la copia).