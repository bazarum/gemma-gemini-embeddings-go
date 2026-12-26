---
name: cliente-ollama-embeddings
description: "Consultar antes de construir, revisar o modificar el cliente de Ollama para EmbeddingGemma 2 en internal/embed: cómo se construye la petición a /api/embed y qué reglas de validación de vectores aplica el cliente."
metadata:
  tipo: referencia
  marcas:
    - {id: 9dff920357ea, tipo: mencion, loop: 0, fecha: 2026-12-26T10:30:23.201618Z, objetivo: build-the-embeddings-search-example-buil, tarea: "04"}
  ultima_marca: 2026-12-26T10:30:23.201618Z
  ultimo_uso_loop: 0
---

# Cliente Ollama de EmbeddingGemma 2: construcción y validación de vectores

Nota de conocimiento registrada por la tarea `04` del objetivo
`build-the-embeddings-search-example-buil`. Cubre una sola preocupación: el
cliente de Ollama en `internal/embed` y su regla de validación de vectores.

El contrato del paquete (`Kind`, `Text`, `Embedder`) y los literales exactos
de los prefijos viven en una sola fuente: consultar
[embed-contrato-y-prefijos.md](embed-contrato-y-prefijos.md). Esta nota no los
duplica; el cliente los consume (la función única de prefijos del paquete,
`TextString`, serializa cada `Text` antes de enviarlo).

## Pregunta cubierta

¿Cómo se construye el cliente de Ollama para EmbeddingGemma 2 y por qué el
cliente rechaza algunos vectores que el servidor responde sin error?

## Conclusión

Evidencia: `internal/embed/ollama.go` en el commit `f7779f0` y la sección
«EmbeddingGemma 2 con Ollama» de [02-arquitectura.md](../../docs/specs/02-arquitectura.md)
(líneas 50–56).

### Construcción del cliente

- Petición `POST /api/embed` con `net/http`, sin dependencias externas.
- URL base `http://localhost:11434` por defecto; la variable de entorno
  `OLLAMA_HOST` la cambia si está presente (`NewOllama`, líneas 28–31).
- El modelo se envía con la etiqueta completa `embeddinggemma-2:270m-q8_0-text`,
  para que el resultado sea repetible.
- El cuerpo JSON incluye `"truncate": false` de forma explícita (línea 57):
  un texto demasiado largo debe dar error en el servidor, no recortarse en
  silencio.

### Regla de validación de vectores

La ficha del modelo advierte que en float16 EmbeddingGemma 2 da NaN o vectores
degradados **sin error**. Por eso el cliente no confía en la respuesta y
rechaza, con error:

- Un número de vectores distinto al de textos enviados (la spec 02 fija «un
  vector por texto, en el mismo orden»).
- Un vector vacío.
- Un vector de solo ceros.
- Cualquier vector con al menos una dimensión NaN, detectada con
  `math.IsNaN` (línea 89).

El cliente además reporta el campo `error` que el servidor incluya en la
respuesta JSON y exige estado HTTP 200.

## Tareas que la consumen

- `04. Cliente Ollama con validación de vectores` (objetivo
  `build-the-embeddings-search-example-buil`): consulta esta nota al construir
  y revisar `internal/embed/ollama.go` y sus pruebas con `httptest`, para
  conservar la validación completa y el `truncate: false` explícito.