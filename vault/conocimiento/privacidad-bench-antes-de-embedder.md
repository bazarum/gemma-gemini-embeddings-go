---
name: privacidad-bench-antes-de-embedder
description: "Read before touching runBench's Gemini path in main.go: the privacy warning (how many texts, to which service) must precede building any embedder, and without -allow-cloud no Gemini client is built at all (criterion B5)."
metadata:
  tipo: pitfall
  marcas:
    - {id: 0345fc4c230b, tipo: mencion, loop: 0, fecha: 2026-12-26T13:44:33.882768Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: "06"}
    - {id: 3832f973b16c, tipo: mencion, loop: 0, fecha: 2026-12-26T13:44:27.070847Z, objetivo: write-the-bench-code-finish-bench-as-des, tarea: stream-1/06}
  ultima_marca: 2026-12-26T13:44:33.882768Z
  ultimo_uso_loop: 0
---

# bench: el aviso de privacidad precede a construir cualquier embedder

- **Regla**: sin `-allow-cloud`, `runBench` no construye ningún embedder de Gemini. El aviso de privacidad (cuántos textos y a qué servicio) se emite antes de construir cualquier embedder; si falta `-allow-cloud`, gemini se retira de la lista, no hay cliente, ni credencial, ni petición, y el informe dice que Gemini se omitió (`skippedGeminiNote`, "Gemini was skipped").
- **Por qué es un pitfall y no algo obvio**: el orden importa. Construir el cliente antes del aviso parece inocuo porque el aviso impediría el envío posterior; pero el propio cliente ya es un efecto observable (conexión, posible request). El fallo real: la primera versión construía el cliente de Gemini antes del aviso, de modo que el servidor de prueba de B5 recibió **1 llamada** y la prueba literal `TestB5NoCallsWithoutAllowCloud` lo destapó (criterio B5 de la spec 04: sin `-allow-cloud` el cliente Gemini recibe cero llamadas).
- **La seam que lo hace testeable**: `newEmbedder` es una variable (`main.go:675`, `var newEmbedder = buildEmbedder`), no una función fija. La prueba sustituye la fábrica en proceso: gemma recibe el embedder `fake` y gemini un `GeminiEmbedder` apuntado a un `httptest` que registra cada llamada (`countingGeminiServer`, tras `WithGeminiBaseURL` con clave falsa vía `t.Setenv`). Sin seam, "cero llamadas" no se podría comprobar sin red.
- **Evidencia** (producto commiteado, no informes): `main.go` — flag `-allow-cloud`, aviso con `skippedGeminiNote` y retirada de gemini antes del bucle de embedders, seam `newEmbedder` (commits de2cebc y 3570107); `main_test.go` — `TestB5NoCallsWithoutAllowCloud` (3570107); specs fuente: 04 (criterio B5, aviso previo a cualquier envío) y 05 (opciones de `bench`).
- **Contraste con notas existentes**: `pitfalls-genai-embedding-v1-85` cubre credenciales y saneo de errores del cliente genai, no el orden aviso/construcción; `concilio vault candidatas`/`fts5` sobre privacidad/aviso no devuelven ninguna nota activa o archivada que lo cubra. Nota creada por eso.
- Nota creada en esta iteración de Ralph. El reparto pedido se consultó igual que en las hojas anteriores de esta área: los runbooks y specs de reparto citados (`runbooks/partir-notas-grandes.md`, `spec/vault/convencion-tipo-de-documento.md`) no existen en este repositorio, así que no hubo reparto que aplicar; el frontmatter sigue la convención de las notas existentes de `vault/conocimiento/` (tipo en `metadata.tipo`, `name` en kebab-case, `description` de una línea que dice cuándo consultar la nota). La primera marca de Ralph la escribe el loop al cerrar la hoja con `concilio vault marcar`.