---
name: pitfall-json-no-estandar-ollama
description: "Consultar antes de decodificar la respuesta JSON del cliente de Ollama (`/api/embed`) o de escribir un parser que reciba vectores con NaN/Infinity: por qué `encoding/json` rechaza los literales no estándar que emite Ollama y cómo restaurarlos a cadenas entrecomilladas para que el vector llegue a la validación propia en vez de morir en el parseo."
metadata:
  # tipo permitido: spec|decision|metodologia|pitfall|referencia|workflow|interfaz|pantalla|evidencia|historia
  tipo: pitfall
  marcas:
    - {id: 336e364a6861, tipo: mencion, loop: 0, fecha: 2026-12-26T10:56:44.772699Z, objetivo: build-the-embeddings-search-example-buil, tarea: "09"}
    - {id: 9c6251c6df81, tipo: mencion, loop: 0, fecha: 2026-12-26T10:56:29.025801Z, objetivo: build-the-embeddings-search-example-buil, tarea: stream-1/09}
  ultima_marca: 2026-12-26T10:56:44.772699Z
  ultimo_uso_loop: 0
---

# Ollama emite `NaN`/`Infinity` sin comillas: JSON no estándar

## Pregunta investigada

El cliente de Ollama decodifica la respuesta de `/api/embed` con
`json.Unmarshal`. ¿Qué pasa cuando Ollama devuelve un vector con NaN (o con
`Infinity`/`-Infinity`) en vez de un número válido?

## Hallazgo

Ollama, al serializar un vector roto, emite los literales `NaN`, `Infinity` y
`-Infinity` **sin comillas**, que no son JSON válido: `encoding/json` los
rechaza al decodificar. El fallo ocurre **antes** de la validación propia de
vectores (vacío / de ceros / con NaN), así que un vector con NaN no llega a la
comprobación A4 con el `ID` del texto: muere en el parseo con un error de
decodificación que no nombra al texto.

## Solución

Antes de `json.Unmarshal`, reescribir el cuerpo de la respuesta de modo que los
tres literales se conviertan en cadenas entrecomilladas (`"NaN"`,
`"Infinity"`, `"-Infinity"`); un tipo de número con `UnmarshalJSON` propio los
reconoce y los devuelve a valores `float`. El número crudo no se toca: solo se
reemplazan los literales fuera de las cadenas. Así el vector con NaN llega a la
validación A4 (con el `ID` del texto) en vez de morir en el parseo.

Evidencia commiteada (commit 7e2a7b8):

- `internal/embed/ollama.go`: `ollamaValue` (líneas 16–60, `UnmarshalJSON`
  reconoce las formas entrecomilladas y las convierte con `math.Inf`/`math.NaN`),
  `restoreNonStandardNumbers` (líneas 179–184, escanea el cuerpo y reescribe
  solo los literales fuera de cadenas), llamado en `Embed` en la línea 135 antes
  de `json.Unmarshal`.
- `internal/embed/ollama_test.go`: caso NaN end-to-end contra servidor
  `httptest` (líneas 145–148, un `[NaN]` crudo que debe terminar en error con el
  `ID` del texto), y decodificador directo (líneas 192–202, `TestOllamaNumber
  NonStandardLiterals` comprueba `"NaN"`, `"Infinity"`, `"-Infinity"` y números
  ordinarios).

## Relación con el lado Gemini

El mismo problema en el cliente de Gemini está documentado en
[pitfalls-genai-embedding-v1-85.md](pitfalls-genai-embedding-v1-85.md) (d):
JSON no admite `NaN` y la librería `google.golang.org/genai` lo rechaza al
decodificar, así que un NaN por servidor produce un error de decodificación sin
`ID`. Aquí el caso es el de Ollama y la mitigación es propia (reescribir los
literales antes de decodificar) para que la validación A4 sí reciba el vector.

## Referencias

- Cliente Ollama y validación de vectores:
  [cliente-ollama-embeddings.md](cliente-ollama-embeddings.md).
- Gotchas del cliente Gemini: [pitfalls-genai-embedding-v1-85.md](pitfalls-genai-embedding-v1-85.md).
- Spec de referencia: `docs/specs/02-arquitectura.md` (fuente de verdad; el vault no la copia).