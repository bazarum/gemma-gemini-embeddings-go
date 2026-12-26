---
name: decision-firmas-minimas-sin-firma-en-spec
description: "Consultar cuando la spec nombre símbolos (funciones, tipos) sin fijar sus firmas: el ejecutor declara una firma mínima coherente con el uso, la deja constancia en la evidencia de la tarea y no reinterpreta la spec."
metadata:
  # tipo permitido: spec|decision|metodologia|pitfall|referencia|workflow|interfaz|pantalla|evidencia|historia
  tipo: decision
  marcas:
    - {id: 3a3e2282b325, tipo: mencion, loop: 0, fecha: 2026-12-26T10:25:50.482501Z, objetivo: build-the-embeddings-search-example-buil, tarea: "03"}
    - {id: a5132e367e8b, tipo: mencion, loop: 0, fecha: 2026-12-26T10:30:46.6055Z, objetivo: build-the-embeddings-search-example-buil, tarea: "04"}
  ultima_marca: 2026-12-26T10:30:46.6055Z
  ultimo_uso_loop: 0
---

# Firmas mínimas cuando la spec solo nombra símbolos

## Decisión

Cuando la spec nombra símbolos (funciones, métodos, tipos) sin fijar sus firmas
literales, el ejecutor declara una firma mínima coherente con el uso que la
propia spec describe, y deja constancia explícita de esa elección en la línea
de evidencia de la tarea. La spec no se reinterpretar ni se amplía: la firma
mínima solo hace operativo lo que la spec ya nombra, y la evidencia registra
qué firmas se declararon y por qué son coherentes con el uso descrito.

Esto no aplica a literales (texto, prefijos, constantes de contenido): esos se
copian al pie de la letra y sus ambigüedades se declaran como pregunta, según
`vault/conocimiento/pitfalls-literalidad-y-fuente-unica-de-literales.md`. Las
firmas son estructura, no contenido: una firma mínima declarada no altera lo
que la spec dice.

## Evidencia

Tarea `stream-1/03` de `build-the-embeddings-search-example-buil`, tres commits
con el mismo patrón, cada uno con su línea de evidencia de la subtarea 4–6:

- 4690546 — `internal/vector/vector.go`: `Normalize([]float32) []float32`,
  `Truncate([]float32, int) []float32`, `Cosine(a, b []float32) float32`,
  `TopK([]float32, int) []int`. La spec 02 (línea 12) solo nombra
  «Normalize, Truncate, Cosine, TopK (funciones puras)», sin firmas. Las firmas
  se derivaron del uso: recorte local de Gemini a 768 (`Truncate`), similitud
  coseno entre embeddings, ranking TopK.
- 7d3d622 — `internal/bm25/bm25.go`: `Search(query string, corpus []string,
  k int) []int`. La spec 02 (línea 13) solo nombra «búsqueda por palabras, sin
  dependencias», sin firma. Firma mínima coherente con el uso: ranking de
  documentos por palabra clave.
- 3cb1795 — `internal/eval/eval.go`: `Hit(rank, k int) bool`,
  `MRR(rank, topK int) float64`, `Report(searcher string, hits1, hits5 int,
  mrrSum float64, total int) string`. La spec 03 define las métricas (acierto
  en el primer resultado, acierto entre los 5 primeros, MRR@10, siempre con el
  número de aciertos y el total) y la spec 02 (línea 15) solo nombra
  «métricas, caché e informe», sin firmas. Las firmas se derivaron de esas
  definiciones: rango 1-based, suma de MRR como `float64`, informe con aciertos
  y total.

En los tres casos las specs nombran solo los símbolos; las firmas las declaró el
ejecutor como mínimo coherente con el uso y quedó constancia en la evidencia de
cada subtarea.

Tarea `stream-1/04` de `build-the-embeddings-search-example-buil`, dos commits
sobre `internal/embed/` con el mismo patrón, anclados a la línea de evidencia de
la subtarea de implementación:

- 05f1114 — `internal/embed/embedder.go`: la spec 02 (sección «Contrato»)
  nombra los tipos `Kind`, `Text` e `Embedder` sin fijar sus firmas literales;
  el esqueleto declaró el contrato y, además, un stub privado `prefix(Text)
  string` con cuerpo `panic("no implementado")`, que es estructura declarada
  por el ejecutor, no firma de la spec.
- f7779f0 — el cliente y la validación que la spec 02 nombra en la sección
  «EmbeddingGemma 2 con Ollama» (líneas 50–56: `POST /api/embed`, defecto
  `http://localhost:11434`, `OLLAMA_HOST`, modelo con etiqueta completa,
  `truncate:false` y comprobación de cada vector) quedaron sin firma literal en
  la spec, y el ejecutor declaró `NewOllama() *Ollama` y `Embed(ctx
  context.Context, texts []Text) ([][]float32, error)` en
  `internal/embed/ollama.go`, la firma mínima que exige el contrato `Embedder`
  ya fijado. La función única de prefijos, además, quedó como `TextString(Text)
  string` en el artefacto propio `internal/embed/prefix.go`, y el stub
  `prefix` de `embedder.go` (commit 05f1114) se eliminó para cumplir el
  invariante del paquete: ningún fichero declara la función con cuerpo
  `panic("no implementado")`.

En este cuarto caso la firma de `Embed` no fue una elección libre: el contrato
`Embedder` de `embedder.go` (declarado a su vez según la spec 02) la exigía, y
la evidencia de la subtarea registra por qué `TextString` vive en `prefix.go`
y por qué desapareció el stub.

## Regla práctica

1. Comprobar si la spec fija la firma literalmente; si no, no inventar una
   firma «rica» (parámetros opcionales, configuraciones, errores añadidos).
2. Declarar la firma mínima que el uso descrito en la spec exige y nada más.
3. Anotar en la evidencia de la tarea: símbolo, firma declarada y por qué es
   coherente con el uso, señalando que la spec solo nombra el símbolo.
4. Si la duda afecta a comportamiento visible (no a estructura), es pregunta,
   no decisión: se declara y se pausa, según el pitfall de literalidad.